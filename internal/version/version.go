// Package version reports the build version. Release builds set Version and
// Commit with -ldflags; other builds fall back to the VCS data Go embeds.
package version

import (
	"fmt"
	"runtime/debug"
)

// Version and Commit are set at build time (see magefile.go).
var (
	Version = "dev"
	Commit  = ""
)

// String returns "avis <version> (<commit>)".
func String() string {
	v, c := Version, Commit
	if c == "" {
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, s := range info.Settings {
				if s.Key == "vcs.revision" {
					c = s.Value
				}
			}
		}
	}
	if c == "" {
		c = "unknown"
	}
	if len(c) > 12 {
		c = c[:12]
	}
	return fmt.Sprintf("avis %s (%s)", v, c)
}
