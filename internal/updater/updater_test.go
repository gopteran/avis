package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeSource struct {
	rels  []Release
	files map[string][]byte // url -> content
	down  bool
}

func (f *fakeSource) Releases(context.Context) ([]Release, error) {
	if f.down {
		return nil, errors.New("dial tcp: no route to host")
	}
	return f.rels, nil
}

func (f *fakeSource) Fetch(_ context.Context, url string) ([]byte, error) {
	if f.down {
		return nil, errors.New("dial tcp: no route to host")
	}
	b, ok := f.files[url]
	if !ok {
		return nil, fmt.Errorf("404 %s", url)
	}
	return b, nil
}

// add publishes a release. reqs is the content of requirements.json.
func (f *fakeSource) add(tag string, age time.Duration, reqs string) {
	if f.files == nil {
		f.files = map[string][]byte{}
	}
	bin := "binary of " + tag
	name := assetName(tag, "amd64")
	sum := func(b string) string { s := sha256.Sum256([]byte(b)); return hex.EncodeToString(s[:]) }
	content := map[string]string{
		name:                             bin,
		name + bundleSuffix:              "bundle",
		requirementsAsset:                reqs,
		requirementsAsset + bundleSuffix: "bundle",
		checksumsAsset:                   fmt.Sprintf("%s  %s\n%s  %s\n", sum(bin), name, sum(reqs), requirementsAsset),
	}
	rel := Release{Tag: tag, Published: time.Now().Add(-age), Assets: map[string]string{}}
	for n, c := range content {
		url := "https://example.test/" + tag + "/" + n
		rel.Assets[n] = url
		f.files[url] = []byte(c)
	}
	f.rels = append(f.rels, rel)
}

// corrupt changes a downloaded file without updating checksums.txt.
func (f *fakeSource) corrupt(tag, name string) {
	f.files["https://example.test/"+tag+"/"+name] = []byte("tampered")
}

type fakeAttestor struct{ reject bool }

func (a fakeAttestor) Verify(context.Context, []byte, string, string) error {
	if a.reject {
		return errors.New("attestation does not prove that the repo built this file")
	}
	return nil
}

type fakeService struct {
	t        *testing.T
	dir      string
	restarts []string // version that "current" pointed at for each restart
	badTag   string   // restart fails while current points at this version
}

func (s *fakeService) Restart(context.Context) error {
	target, err := os.Readlink(filepath.Join(s.dir, "current"))
	if err != nil {
		s.t.Fatal(err)
	}
	tag := filepath.Base(target)
	s.restarts = append(s.restarts, tag)
	if tag == s.badTag {
		return errors.New("Job for avis.service failed: timeout waiting for READY")
	}
	return nil
}

func (s *fakeService) Stable(context.Context, time.Duration) error { return nil }

type env struct {
	t   *testing.T
	dir string
	src *fakeSource
	svc *fakeService
	att fakeAttestor
	log *strings.Builder
	cfg Config
}

const reqsBase = `{"intents":["GUILDS"],"permissions":["MANAGE_ROLES"]}`

// newEnv installs v0.1.0 as the current version.
func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	e := &env{t: t, dir: dir, src: &fakeSource{}, log: &strings.Builder{}}
	e.svc = &fakeService{t: t, dir: dir}
	e.cfg = Config{Enabled: true, Arch: "amd64", InstallDir: dir, StateDir: filepath.Join(dir, "state"), RestartTimeout: time.Second}
	v := filepath.Join(dir, "versions", "v0.1.0")
	must(t, os.MkdirAll(v, 0o755))
	must(t, os.WriteFile(filepath.Join(v, "avis"), []byte("binary of v0.1.0"), 0o755))
	must(t, os.WriteFile(filepath.Join(v, requirementsAsset), []byte(reqsBase), 0o644))
	must(t, os.Symlink(filepath.Join("versions", "v0.1.0"), filepath.Join(dir, "current")))
	e.src.add("v0.1.0", 100*time.Hour, reqsBase)
	return e
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (e *env) run(force string) error {
	e.t.Helper()
	u := &Updater{Cfg: e.cfg, Src: e.src, Att: e.att, Svc: e.svc, Log: slog.New(slog.NewTextHandler(e.log, nil)), Now: time.Now}
	return u.Run(context.Background(), force)
}

func (e *env) current() string {
	e.t.Helper()
	target, err := os.Readlink(filepath.Join(e.dir, "current"))
	must(e.t, err)
	return filepath.Base(target)
}

func (e *env) noChange() {
	e.t.Helper()
	if got := e.current(); got != "v0.1.0" {
		e.t.Fatalf("current = %s, want v0.1.0", got)
	}
	if len(e.svc.restarts) != 0 {
		e.t.Fatalf("service restarted: %v", e.svc.restarts)
	}
}

func TestUpdateSucceeds(t *testing.T) {
	e := newEnv(t)
	e.src.add("v0.1.1", 48*time.Hour, reqsBase)
	e.src.add("v0.2.0", 48*time.Hour, reqsBase)
	must(t, e.run(""))
	if e.current() != "v0.2.0" {
		t.Fatalf("current = %s", e.current())
	}
	if len(e.svc.restarts) != 1 || e.svc.restarts[0] != "v0.2.0" {
		t.Fatalf("restarts = %v", e.svc.restarts)
	}
	got, err := os.ReadFile(filepath.Join(e.dir, "current", "avis"))
	must(t, err)
	if string(got) != "binary of v0.2.0" {
		t.Fatalf("installed %q", got)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "versions", "v0.1.0", "avis")); err != nil {
		t.Fatal("previous version was not kept")
	}
	if !strings.Contains(e.log.String(), "updated") {
		t.Fatalf("no update in log:\n%s", e.log)
	}
	// Up to date now: a second run does nothing.
	must(t, e.run(""))
	if len(e.svc.restarts) != 1 {
		t.Fatal("restarted again")
	}
}

func TestNotReadyRollsBackAndIsNotRetried(t *testing.T) {
	e := newEnv(t)
	e.src.add("v0.1.1", 48*time.Hour, reqsBase)
	e.svc.badTag = "v0.1.1"
	if err := e.run(""); err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("err = %v", err)
	}
	if e.current() != "v0.1.0" {
		t.Fatalf("current = %s, want rollback to v0.1.0", e.current())
	}
	if want := []string{"v0.1.1", "v0.1.0"}; fmt.Sprint(e.svc.restarts) != fmt.Sprint(want) {
		t.Fatalf("restarts = %v, want %v", e.svc.restarts, want)
	}
	if !strings.Contains(e.log.String(), "rolled back") {
		t.Fatalf("rollback not logged:\n%s", e.log)
	}
	// The failed version is not tried again.
	must(t, e.run(""))
	if len(e.svc.restarts) != 2 {
		t.Fatalf("retried a failed version: %v", e.svc.restarts)
	}
	// A newer release is tried.
	e.src.add("v0.1.2", 48*time.Hour, reqsBase)
	must(t, e.run(""))
	if e.current() != "v0.1.2" {
		t.Fatalf("current = %s", e.current())
	}
}

func TestWrongChecksum(t *testing.T) {
	e := newEnv(t)
	e.src.add("v0.1.1", 48*time.Hour, reqsBase)
	e.src.corrupt("v0.1.1", assetName("v0.1.1", "amd64"))
	if err := e.run(""); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v", err)
	}
	e.noChange()
	if _, err := os.Stat(filepath.Join(e.dir, "versions", "v0.1.1")); err == nil {
		t.Fatal("unverified file was installed")
	}
}

func TestWrongAttestation(t *testing.T) {
	e := newEnv(t)
	e.src.add("v0.1.1", 48*time.Hour, reqsBase)
	e.att.reject = true
	if err := e.run(""); err == nil || !strings.Contains(err.Error(), "attestation") {
		t.Fatalf("err = %v", err)
	}
	e.noChange()
}

func TestNoNetwork(t *testing.T) {
	e := newEnv(t)
	e.src.down = true
	if err := e.run(""); !errors.Is(err, ErrNoNetwork) {
		t.Fatalf("err = %v", err)
	}
	e.noChange()
}

func TestWaitsForHuman(t *testing.T) {
	cases := map[string]struct{ tag, reqs string }{
		"new major":      {"v1.0.0", reqsBase},
		"new permission": {"v0.2.0", `{"intents":["GUILDS"],"permissions":["MANAGE_ROLES","KICK_MEMBERS"]}`},
		"new intent":     {"v0.2.0", `{"intents":["GUILDS","GUILD_MEMBERS"],"permissions":["MANAGE_ROLES"]}`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.src.add(c.tag, 48*time.Hour, c.reqs)
			must(t, e.run(""))
			e.noChange()
			if !strings.Contains(e.log.String(), "waiting for approval") {
				t.Fatalf("not logged:\n%s", e.log)
			}
			// A human approves by naming the version.
			must(t, e.run(c.tag))
			if e.current() != c.tag {
				t.Fatalf("current = %s", e.current())
			}
		})
	}
}

func TestFewerRequirementsGoThrough(t *testing.T) {
	e := newEnv(t)
	e.src.add("v0.2.0", 48*time.Hour, `{"intents":[],"permissions":[]}`)
	must(t, e.run(""))
	if e.current() != "v0.2.0" {
		t.Fatalf("current = %s", e.current())
	}
}

func TestSettings(t *testing.T) {
	t.Run("disabled", func(t *testing.T) {
		e := newEnv(t)
		e.cfg.Enabled = false
		e.src.add("v0.1.1", 48*time.Hour, reqsBase)
		must(t, e.run(""))
		e.noChange()
	})
	t.Run("min age", func(t *testing.T) {
		e := newEnv(t)
		e.cfg.MinAge = 24 * time.Hour
		e.src.add("v0.1.1", 2*time.Hour, reqsBase)
		must(t, e.run(""))
		e.noChange()
		e.cfg.MinAge = time.Hour
		must(t, e.run(""))
		if e.current() != "v0.1.1" {
			t.Fatalf("current = %s", e.current())
		}
	})
	t.Run("pin", func(t *testing.T) {
		e := newEnv(t)
		e.cfg.Pin = "v0.1.0"
		e.src.add("v0.1.1", 48*time.Hour, reqsBase)
		must(t, e.run(""))
		e.noChange()
	})
	t.Run("go back by hand", func(t *testing.T) {
		e := newEnv(t)
		e.src.add("v0.1.1", 48*time.Hour, reqsBase)
		must(t, e.run(""))
		must(t, e.run("v0.1.0"))
		if e.current() != "v0.1.0" {
			t.Fatalf("current = %s", e.current())
		}
	})
	t.Run("drafts and prereleases are not listed", func(t *testing.T) {
		if _, err := ParseVersion("v0.2.0-rc1"); err == nil {
			t.Fatal("prerelease parsed as a release")
		}
	})
}

func TestFreshInstall(t *testing.T) {
	e := newEnv(t)
	must(t, os.Remove(filepath.Join(e.dir, "current")))
	must(t, e.run(""))
	if e.current() != "v0.1.0" || len(e.svc.restarts) != 1 {
		t.Fatalf("current = %s, restarts = %v", e.current(), e.svc.restarts)
	}
}

func TestSecondRunIsRefused(t *testing.T) {
	e := newEnv(t)
	must(t, os.MkdirAll(e.cfg.StateDir, 0o750))
	unlock, err := lock(filepath.Join(e.cfg.StateDir, "lock"))
	must(t, err)
	defer unlock()
	if err := e.run(""); err == nil || !strings.Contains(err.Error(), "another") {
		t.Fatalf("err = %v", err)
	}
	_ = io.Discard
}
