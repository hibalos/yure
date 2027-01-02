// Package updater resolves, verifies, and applies self-updates for yure binaries.
package updater

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrInvalidVersion indicates that a version string is not a strict vMAJOR.MINOR.PATCH tag.
var ErrInvalidVersion = errors.New("invalid semantic version")

// SemVer represents a strict MAJOR.MINOR.PATCH semantic version.
type SemVer struct {
	Major int
	Minor int
	Patch int
}

func parseStrictUint(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	if len(s) > 1 && s[0] == '0' {
		return 0, false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// ParseSemVer parses a strict "vMAJOR.MINOR.PATCH" version tag.
// Pre-release suffixes, build metadata, leading zeros, and non-SemVer tags such as "models-v2" are rejected.
func ParseSemVer(s string) (SemVer, bool) {
	trimmed := strings.TrimSpace(s)
	if !strings.HasPrefix(trimmed, "v") {
		return SemVer{}, false
	}
	parts := strings.Split(trimmed[1:], ".")
	if len(parts) != 3 {
		return SemVer{}, false
	}
	major, ok1 := parseStrictUint(parts[0])
	minor, ok2 := parseStrictUint(parts[1])
	patch, ok3 := parseStrictUint(parts[2])
	if !ok1 || !ok2 || !ok3 {
		return SemVer{}, false
	}
	return SemVer{Major: major, Minor: minor, Patch: patch}, true
}

// IsSemVer reports whether s is a strict "vMAJOR.MINOR.PATCH" version tag.
func IsSemVer(s string) bool {
	_, ok := ParseSemVer(s)
	return ok
}

// NormalizeExplicitVersion trims s, optionally prepends "v", and validates strict SemVer format.
func NormalizeExplicitVersion(s string) (string, error) {
	trimmed := strings.TrimSpace(s)
	if !strings.HasPrefix(trimmed, "v") && IsSemVer("v"+trimmed) {
		trimmed = "v" + trimmed
	}
	if !IsSemVer(trimmed) {
		return "", fmt.Errorf("%w: %q (expected vMAJOR.MINOR.PATCH)", ErrInvalidVersion, s)
	}
	return trimmed, nil
}

// CompareVersions compares two strict SemVer strings and returns -1, 0, or +1.
func CompareVersions(a, b string) (int, error) {
	va, okA := ParseSemVer(a)
	vb, okB := ParseSemVer(b)
	if !okA || !okB {
		return 0, fmt.Errorf("%w: cannot compare %q and %q", ErrInvalidVersion, a, b)
	}
	if c := cmp.Compare(va.Major, vb.Major); c != 0 {
		return c, nil
	}
	if c := cmp.Compare(va.Minor, vb.Minor); c != 0 {
		return c, nil
	}
	return cmp.Compare(va.Patch, vb.Patch), nil
}
