package updater

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/gopteran/avis/internal/requirements"
)

// Config is the per-installation configuration.
type Config struct {
	Enabled bool          // automatic updates on or off
	Pin     string        // when set, stay on exactly this version
	MinAge  time.Duration // wait this long after a release before installing it
	Arch    string        // amd64 or arm64

	InstallDir string // holds versions/<tag>/ and the "current" symlink
	StateDir   string // holds state.json and the lock

	Settle         time.Duration // the service must stay active this long after a restart
	RestartTimeout time.Duration
}

// ErrNoNetwork is wrapped when releases cannot be listed. Nothing was changed.
var ErrNoNetwork = errors.New("cannot reach GitHub")

// Updater runs one update check.
type Updater struct {
	Cfg Config
	Src Source
	Att Attestor
	Svc Service
	Log *slog.Logger
	Now func() time.Time
}

type state struct {
	// Failed versions are never tried again automatically.
	Failed []string `json:"failed,omitempty"`
}

func assetName(tag, arch string) string { return fmt.Sprintf("avis_%s_linux_%s", tag, arch) }

const (
	checksumsAsset    = "checksums.txt"
	requirementsAsset = "requirements.json"
	bundleSuffix      = ".sigstore.json"
)

// Run checks for a newer release and installs it. With force set (a version
// chosen by a human) that exact version is installed, regardless of
// Enabled, the wait time, approval rules and earlier failures.
func (u *Updater) Run(ctx context.Context, force string) error {
	if u.Now == nil {
		u.Now = time.Now
	}
	if !u.Cfg.Enabled && force == "" {
		u.Log.Info("automatic updates are off")
		return nil
	}
	if err := os.MkdirAll(u.Cfg.StateDir, 0o750); err != nil {
		return err
	}
	unlock, err := lock(filepath.Join(u.Cfg.StateDir, "lock"))
	if err != nil {
		return err
	}
	defer unlock()

	st, err := u.loadState()
	if err != nil {
		return err
	}
	cur, err := u.current()
	if err != nil {
		return err
	}

	rels, err := u.Src.Releases(ctx)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNoNetwork, err)
	}
	rel, ok := u.choose(rels, cur, st, force)
	if !ok {
		return nil
	}

	// Small files first: they decide whether this release may go in unattended.
	sums, err := u.fetchSums(ctx, rel)
	if err != nil {
		return err
	}
	reqJSON, err := u.fetchVerified(ctx, rel, requirementsAsset, sums)
	if err != nil {
		return err
	}
	want, err := requirements.Parse(reqJSON)
	if err != nil {
		return err
	}
	if force == "" && u.Cfg.Pin == "" && cur != nil {
		if why := u.needsHuman(*cur, rel.Tag, want); why != "" {
			u.Log.Warn("update is waiting for approval; install it with: avis-updater -version "+rel.Tag,
				"version", rel.Tag, "current", cur.String(), "reason", why)
			return nil
		}
	}

	bin, err := u.fetchVerified(ctx, rel, assetName(rel.Tag, u.Cfg.Arch), sums)
	if err != nil {
		return err
	}
	return u.install(ctx, rel.Tag, cur, bin, reqJSON, st, force != "")
}

// choose picks the release to install, or false when there is nothing to do.
func (u *Updater) choose(rels []Release, cur *Version, st state, force string) (Release, bool) {
	byTag := map[string]Release{}
	for _, r := range rels {
		byTag[r.Tag] = r
	}
	if target := cmpOr(force, u.Cfg.Pin); target != "" {
		v, err := ParseVersion(target)
		if err != nil {
			u.Log.Error("bad version", "err", err)
			return Release{}, false
		}
		r, ok := byTag[target]
		switch {
		case !ok:
			u.Log.Error("that version is not a published release", "version", target)
		case cur != nil && *cur == v:
			u.Log.Info("already on the requested version", "version", target)
		case force == "" && slices.Contains(st.Failed, target):
			u.Log.Warn("pinned version failed before and is not retried; use -version to force", "version", target)
		default:
			return r, true
		}
		return Release{}, false
	}

	var best Release
	var bestV Version
	for _, r := range rels {
		v, err := ParseVersion(r.Tag)
		if err != nil || slices.Contains(st.Failed, r.Tag) {
			continue
		}
		if cur != nil && v.Compare(*cur) <= 0 {
			continue
		}
		if u.Now().Sub(r.Published) < u.Cfg.MinAge {
			continue
		}
		if best.Tag == "" || v.Compare(bestV) > 0 {
			best, bestV = r, v
		}
	}
	if best.Tag == "" {
		u.Log.Info("up to date", "current", verStr(cur))
		return Release{}, false
	}
	return best, true
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func verStr(v *Version) string {
	if v == nil {
		return "none"
	}
	return v.String()
}

// needsHuman says why a release may not be installed unattended, or "".
func (u *Updater) needsHuman(cur Version, tag string, want requirements.Requirements) string {
	v, _ := ParseVersion(tag)
	if v.Major != cur.Major {
		return "new major version"
	}
	have, err := os.ReadFile(filepath.Join(u.Cfg.InstallDir, "versions", cur.String(), requirementsAsset))
	if err != nil {
		return "requirements of the installed version are unknown"
	}
	haveReq, err := requirements.Parse(have)
	if err != nil {
		return "requirements of the installed version are unreadable"
	}
	if added := haveReq.Added(want); len(added) > 0 {
		return "needs more from Discord: " + strings.Join(added, ", ")
	}
	return ""
}

func (u *Updater) fetchSums(ctx context.Context, rel Release) (map[string]string, error) {
	url, ok := rel.Assets[checksumsAsset]
	if !ok {
		return nil, fmt.Errorf("release %s has no %s", rel.Tag, checksumsAsset)
	}
	data, err := u.Src.Fetch(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", checksumsAsset, err)
	}
	sums := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		if f := strings.Fields(sc.Text()); len(f) == 2 {
			sums[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
		}
	}
	return sums, nil
}

// fetchVerified downloads a release asset and returns it only when its
// checksum matches and its attestation proves the release workflow built it.
func (u *Updater) fetchVerified(ctx context.Context, rel Release, name string, sums map[string]string) ([]byte, error) {
	url, ok := rel.Assets[name]
	if !ok {
		return nil, fmt.Errorf("release %s has no %s", rel.Tag, name)
	}
	want, ok := sums[name]
	if !ok {
		return nil, fmt.Errorf("%s is not listed in %s", name, checksumsAsset)
	}
	data, err := u.Src.Fetch(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", name, err)
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if got != want {
		return nil, fmt.Errorf("checksum of %s does not match: got %s, %s lists %s", name, got, checksumsAsset, want)
	}
	burl, ok := rel.Assets[name+bundleSuffix]
	if !ok {
		return nil, fmt.Errorf("release %s has no attestation for %s", rel.Tag, name)
	}
	bundle, err := u.Src.Fetch(ctx, burl)
	if err != nil {
		return nil, fmt.Errorf("download attestation of %s: %w", name, err)
	}
	if err := u.Att.Verify(ctx, bundle, got, rel.Tag); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return data, nil
}

// install puts the verified version in place, swaps, restarts and rolls back
// on failure.
func (u *Updater) install(ctx context.Context, tag string, prev *Version, bin, reqJSON []byte, st state, forced bool) error {
	dir := filepath.Join(u.Cfg.InstallDir, "versions", tag)
	if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- must be readable by the service user
		return err
	}
	if err := writeFile(filepath.Join(dir, "avis"), bin, 0o755); err != nil { // #nosec G302 -- executable
		return err
	}
	if err := writeFile(filepath.Join(dir, requirementsAsset), reqJSON, 0o644); err != nil { // #nosec G306
		return err
	}

	u.Log.Info("installing", "version", tag, "previous", verStr(prev))
	if err := u.switchTo(ctx, tag); err != nil {
		u.Log.Error("update failed", "version", tag, "err", err)
		if prev == nil {
			return fmt.Errorf("install %s: %w", tag, err)
		}
		// Forget the failure of a human-chosen version the next time; but never retry it automatically.
		st.Failed = append(slices.DeleteFunc(st.Failed, func(s string) bool { return s == tag }), tag)
		if serr := u.saveState(st); serr != nil {
			u.Log.Error("could not record the failed version", "err", serr)
		}
		u.Log.Warn("rolling back", "to", prev.String(), "from", tag)
		if rerr := u.switchTo(ctx, prev.String()); rerr != nil {
			u.Log.Error("ROLLBACK FAILED, the service may be down", "to", prev.String(), "err", rerr)
			return fmt.Errorf("update to %s failed (%v) and rollback to %s failed: %w", tag, err, prev, rerr)
		}
		u.Log.Warn("rolled back", "version", prev.String(), "failed", tag)
		return fmt.Errorf("update to %s failed, rolled back to %s: %w", tag, prev, err)
	}
	if forced {
		st.Failed = slices.DeleteFunc(st.Failed, func(s string) bool { return s == tag })
		_ = u.saveState(st)
	}
	u.Log.Info("updated", "version", tag, "previous", verStr(prev))
	u.prune(tag, prev)
	return nil
}

// switchTo points "current" at tag and restarts the service; the restart
// stops the old process before the new one starts, so two never overlap.
func (u *Updater) switchTo(ctx context.Context, tag string) error {
	link := filepath.Join(u.Cfg.InstallDir, "current")
	tmp := link + ".new"
	_ = os.Remove(tmp)
	if err := os.Symlink(filepath.Join("versions", tag), tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, link); err != nil {
		return err
	}
	rctx, cancel := context.WithTimeout(ctx, u.Cfg.RestartTimeout)
	defer cancel()
	if err := u.Svc.Restart(rctx); err != nil {
		return err
	}
	return u.Svc.Stable(rctx, u.Cfg.Settle)
}

// current returns the installed version, or nil on a fresh install.
func (u *Updater) current() (*Version, error) {
	target, err := os.Readlink(filepath.Join(u.Cfg.InstallDir, "current"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v, err := ParseVersion(filepath.Base(target))
	if err != nil {
		return nil, fmt.Errorf("current points at %q: %w", target, err)
	}
	return &v, nil
}

// prune keeps the current and previous version and removes the rest.
func (u *Updater) prune(keep string, prev *Version) {
	entries, err := os.ReadDir(filepath.Join(u.Cfg.InstallDir, "versions"))
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Name() == keep || (prev != nil && e.Name() == prev.String()) {
			continue
		}
		if _, err := ParseVersion(e.Name()); err == nil {
			_ = os.RemoveAll(filepath.Join(u.Cfg.InstallDir, "versions", e.Name()))
		}
	}
}

func (u *Updater) loadState() (state, error) {
	var st state
	data, err := os.ReadFile(filepath.Join(u.Cfg.StateDir, "state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	return st, json.Unmarshal(data, &st)
}

func (u *Updater) saveState(st state) error {
	data, _ := json.Marshal(st)
	return writeFile(filepath.Join(u.Cfg.StateDir, "state.json"), data, 0o600)
}

// writeFile writes atomically: a partial file is never visible under name.
func writeFile(name string, data []byte, mode os.FileMode) error {
	tmp := name + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	return os.Rename(tmp, name)
}

// lock takes an exclusive lock so two update runs never overlap.
func lock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) // #nosec G304 -- path is in our state dir
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil { // #nosec G115 -- fd fits int
		f.Close()
		return nil, errors.New("another avis-updater is running")
	}
	return func() { f.Close() }, nil
}
