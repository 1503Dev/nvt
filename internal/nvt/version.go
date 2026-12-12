package nvt

import (
	"fmt"
	"sort"
	"strings"
)

// NormalizeVersion turns "22.1.0", "v22.1.0" and "V22.1.0" into "v22.1.0".
// It returns an empty string for empty input.
func NormalizeVersion(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if s == "" {
		return ""
	}
	return "v" + s
}

// StripV removes a leading v/V from a version string.
func StripV(s string) string {
	s = strings.TrimSpace(s)
	return strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
}

// IsFullVersion reports whether s is a full semantic version x.y.z[-pre].
func IsFullVersion(s string) bool {
	p, err := parsePartialVersion(s)
	return err == nil && p.Precision == 3
}

// CompareVersions compares two version strings using semantic-version rules.
// It returns -1, 0 or 1. Versions that cannot be parsed sort before valid ones.
func CompareVersions(a, b string) int {
	av, aerr := parseInstalledVersion(a)
	bv, berr := parseInstalledVersion(b)
	if aerr == nil && berr == nil {
		return compareSemVersion(av, bv)
	}
	switch {
	case aerr == nil && berr != nil:
		return 1
	case aerr != nil && berr == nil:
		return -1
	default:
		return strings.Compare(a, b)
	}
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// SortVersions sorts versions in ascending order.
func SortVersions(versions []string) {
	sort.Slice(versions, func(i, j int) bool {
		return CompareVersions(versions[i], versions[j]) < 0
	})
}

// MatchVersion picks the newest installed candidate that satisfies req.
//
// req may be:
//   - "latest": the newest candidate
//   - "lts":    the newest candidate (nvti has no LTS metadata for installed
//     versions, so it behaves like "latest")
//   - a full version: "v22.1.0" or "22.1.0"
//   - a partial version: "22" or "22.1"
//   - a semver-like range: "=26", ">26", "<=26.11.*", ">=20 <22",
//     "20 || 24", "^20", "~26.5", "20 - 22", "!=20.11.1", "*"
//
// When several installed versions match, the highest version is returned.
// For a range such as "26.5" this means the largest installed patch release
// of 26.5.
func MatchVersion(candidates []string, req string) (string, error) {
	req = strings.ToLower(strings.TrimSpace(req))
	if req == "" {
		return "", fmt.Errorf("%s", T("download.version.must.not.be.empty"))
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("%s", T("version.no.node.js.versions.are"))
	}

	if req == "latest" || req == "lts" || req == "current" {
		best := candidates[0]
		for _, c := range candidates[1:] {
			if CompareVersions(c, best) > 0 {
				best = c
			}
		}
		return best, nil
	}

	constraint, err := parseVersionRange(req)
	if err != nil {
		return "", err
	}

	best := ""
	var bestVersion semVersion
	found := false
	for _, candidate := range candidates {
		v, err := parseInstalledVersion(candidate)
		if err != nil {
			continue
		}
		if !constraint.matches(v) {
			continue
		}
		if !found || compareSemVersion(v, bestVersion) > 0 {
			best = candidate
			bestVersion = v
			found = true
		}
	}
	if !found {
		return "", fmt.Errorf("%s", T("version.no.installed.version.satisfies", req))
	}
	return best, nil
}
