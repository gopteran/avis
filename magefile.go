//go:build mage

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

const (
	binaryName = "avis"
	distDir    = "dist"
	cmdPkg     = "./cmd/avis"
	imageTag   = "avis:ci"
)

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

// Build compiles the bot to dist/avis.
func Build() error {
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		return err
	}
	return sh.RunWithV(map[string]string{"CGO_ENABLED": "0"},
		"go", "build", "-o", filepath.Join(distDir, binaryName), cmdPkg)
}

// Docker builds the container image (needs a running Docker).
func Docker() error {
	return sh.RunV("docker", "build", "-t", imageTag, ".")
}

// Clean removes build output.
func Clean() error {
	return os.RemoveAll(distDir)
}
