//go:build mage

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"

	"github.com/gopteran/avis/internal/requirements"
)

const (
	distDir    = "dist"
	releaseDir = "dist/release"
	modulePath = "github.com/gopteran/avis"
)

var releaseArchs = []string{"amd64", "arm64"}

var releaseTag = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// Setup downloads the Go module dependencies.
func Setup() error {
	return sh.RunV("go", "mod", "download")
}

// Fmt rewrites all Go files in the canonical format.
func Fmt() error {
	return sh.RunV("gofmt", "-l", "-w", ".")
}

// FmtCheck fails when a Go file is not formatted. It never changes files.
func FmtCheck() error {
	out, err := sh.Output("gofmt", "-l", ".")
	if err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("these files are not formatted, run `mage fmt`:\n%s", out)
	}
	return nil
}

// Lint runs go vet.
func Lint() error {
	return sh.RunV("go", "vet", "./...")
}

// Test runs all unit tests.
func Test() error {
	return sh.RunV("go", "test", "./...")
}

// Check verifies formatting, vets and tests. It fails on the first problem and
// never rewrites files; this is what CI runs.
func Check() {
	mg.SerialDeps(FmtCheck, Lint, Test)
}

// commands lists the programs in cmd/.
func commands() ([]string, error) {
	entries, err := os.ReadDir("cmd")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// compile builds one command as a static binary with the version filled in.
func compile(cmd, goarch, out, version string) error {
	commit, err := sh.Output("git", "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	ldflags := fmt.Sprintf("-s -w -X %s/internal/version.Version=%s -X %s/internal/version.Commit=%s",
		modulePath, version, modulePath, commit)
	env := map[string]string{"CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": goarch}
	return sh.RunWithV(env, "go", "build", "-trimpath", "-ldflags", ldflags, "-o", out, "./cmd/"+cmd)
}

// Build compiles every program in cmd/ into dist/ for this machine's architecture.
func Build() error {
	cmds, err := commands()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		return err
	}
	version, err := sh.Output("git", "describe", "--tags", "--always", "--dirty")
	if err != nil {
		version = "dev"
	}
	for _, c := range cmds {
		if err := compile(c, runtimeArch(), filepath.Join(distDir, c), version); err != nil {
			return err
		}
	}
	return nil
}

func runtimeArch() string {
	if a := os.Getenv("GOARCH"); a != "" {
		return a
	}
	out, err := sh.Output("go", "env", "GOARCH")
	if err != nil {
		return "amd64"
	}
	return out
}

// Release builds the release files for the tag in RELEASE_TAG (for example
// v0.1.0) into dist/release: a binary per program and architecture, the
// requirements of the bot, and checksums.txt over all of them.
func Release() error {
	tag := os.Getenv("RELEASE_TAG")
	if !releaseTag.MatchString(tag) {
		return fmt.Errorf("RELEASE_TAG %q is not a release version like v0.1.0", tag)
	}
	cmds, err := commands()
	if err != nil {
		return err
	}
	if err := os.RemoveAll(releaseDir); err != nil {
		return err
	}
	if err := os.MkdirAll(releaseDir, 0o755); err != nil {
		return err
	}
	for _, c := range cmds {
		for _, arch := range releaseArchs {
			name := fmt.Sprintf("%s_%s_linux_%s", c, tag, arch)
			if err := compile(c, arch, filepath.Join(releaseDir, name), tag); err != nil {
				return err
			}
		}
	}
	reqs, err := sh.Output("go", "run", "./cmd/avis", "requirements")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(releaseDir, "requirements.json"), []byte(reqs+"\n"), 0o644); err != nil {
		return err
	}
	return writeChecksums()
}

func writeChecksums() error {
	entries, err := os.ReadDir(releaseDir)
	if err != nil {
		return err
	}
	var lines []string
	for _, e := range entries {
		if e.Name() == "checksums.txt" || strings.HasSuffix(e.Name(), ".sigstore.json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(releaseDir, e.Name()))
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		lines = append(lines, hex.EncodeToString(sum[:])+"  "+e.Name())
	}
	slices.Sort(lines)
	return os.WriteFile(filepath.Join(releaseDir, "checksums.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// Notes writes dist/notes.md. When the release needs a human to
// approve it (a new major version, or more Discord permissions or intents
// than the previous release) the notes start with a "Needs manual approval"
// line, and avis-updater leaves such a release alone. Needs RELEASE_TAG and
// an authenticated gh.
func Notes() error {
	tag := os.Getenv("RELEASE_TAG")
	if !releaseTag.MatchString(tag) {
		return fmt.Errorf("RELEASE_TAG %q is not a release version like v0.1.0", tag)
	}
	var reasons []string
	prev, _ := sh.Output("gh", "release", "list", "--exclude-drafts", "--exclude-pre-releases", "--limit", "1", "--json", "tagName", "--jq", ".[0].tagName")
	if prev != "" && prev != tag {
		if major(prev) != major(tag) {
			reasons = append(reasons, "new major version ("+prev+" to "+tag+")")
		}
		old, err := sh.Output("gh", "release", "download", prev, "--pattern", "requirements.json", "--output", "-")
		if err != nil {
			reasons = append(reasons, "requirements of "+prev+" are unknown")
		} else {
			oldReq, err := requirements.Parse([]byte(old))
			if err != nil {
				return err
			}
			newData, err := os.ReadFile(filepath.Join(releaseDir, "requirements.json"))
			if err != nil {
				return err
			}
			newReq, err := requirements.Parse(newData)
			if err != nil {
				return err
			}
			if added := oldReq.Added(newReq); len(added) > 0 {
				reasons = append(reasons, "needs more from Discord than "+prev+": "+strings.Join(added, ", "))
			}
		}
	}
	var b strings.Builder
	if len(reasons) > 0 {
		fmt.Fprintf(&b, "**Needs manual approval:** %s. avis-updater will not install this on its own; after updating the bot's permissions in Discord, run `avis-updater -version %s`.\n\n", strings.Join(reasons, "; "), tag)
	}
	return os.WriteFile(filepath.Join(distDir, "notes.md"), []byte(b.String()), 0o644)
}

func major(tag string) string { return strings.SplitN(strings.TrimPrefix(tag, "v"), ".", 2)[0] }

// Clean removes build output.
func Clean() error {
	return os.RemoveAll(distDir)
}
