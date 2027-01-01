// Package updater installs released avis versions: it verifies what it
// downloads, swaps it in, restarts the service and rolls back when the new
// version does not become ready.
package updater

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a plain vMAJOR.MINOR.PATCH release version. Pre-release and
// build suffixes are not released and therefore not accepted.
type Version struct{ Major, Minor, Patch int }

// ParseVersion parses "v1.2.3".
func ParseVersion(tag string) (Version, error) {
	s, ok := strings.CutPrefix(tag, "v")
	parts := strings.Split(s, ".")
	if !ok || len(parts) != 3 {
		return Version{}, fmt.Errorf("not a release version: %q", tag)
	}
	var n [3]int
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 || strconv.Itoa(v) != p {
			return Version{}, fmt.Errorf("not a release version: %q", tag)
		}
		n[i] = v
	}
	return Version{n[0], n[1], n[2]}, nil
}

func (v Version) String() string { return fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch) }

// Compare returns -1, 0 or 1.
func (v Version) Compare(o Version) int {
	for _, d := range [3]int{v.Major - o.Major, v.Minor - o.Minor, v.Patch - o.Patch} {
		if d != 0 {
			if d < 0 {
				return -1
			}
			return 1
		}
	}
	return 0
}
