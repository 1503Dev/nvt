package nvt

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// semVersion is a parsed version used for range matching.
type semVersion struct {
	Major int
	Minor int
	Patch int
	Pre   string // prerelease part without the leading '-'
}

// partialVersion represents a possibly incomplete version or a wildcard.
// Precision is the number of leading numeric components:
//
//	0 -> * / x / X
//	1 -> 26, 26.x, 26.*
//	2 -> 26.5, 26.5.x, 26.5.*
//	3 -> 26.5.11
type partialVersion struct {
	Major     int
	Minor     int
	Patch     int
	Precision int
	Pre       string
}

type rangePredicate func(semVersion) bool

type versionRange struct {
	groups   []rangeGroup // OR of groups
	preBases []semVersion // tuples explicitly given a prerelease in the spec
}
type rangeGroup []rangePredicate // AND of predicates

func (r versionRange) matches(v semVersion) bool {
	// Follow semver range behaviour: a prerelease version only matches when
	// the spec explicitly mentions a prerelease of the same x.y.z tuple.
	if v.Pre != "" && !r.allowsPrerelease(v) {
		return false
	}
	for _, group := range r.groups {
		ok := true
		for _, pred := range group {
			if !pred(v) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func (r versionRange) allowsPrerelease(v semVersion) bool {
	for _, base := range r.preBases {
		if base.Major == v.Major && base.Minor == v.Minor && base.Patch == v.Patch {
			return true
		}
	}
	return false
}

// parseVersionRange parses expressions such as:
//
//	26            26.5          26.5.11
//	=26           >26           <=26.11.*
//	>=20 <22      20 || 24      ^20          ~26.5
//	20 - 22       !=20.11.1     *
func parseVersionRange(spec string) (versionRange, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return versionRange{}, fmt.Errorf("%s", T("range.version.constraint.must.not.be"))
	}

	orParts := strings.Split(spec, "||")
	var result versionRange
	for _, part := range orParts {
		part = strings.TrimSpace(part)
		if part == "" {
			return versionRange{}, fmt.Errorf("%s", T("range.invalid.version.constraint", spec))
		}

		tokens := splitConstraintTokens(part)
		if len(tokens) == 0 {
			return versionRange{}, fmt.Errorf("%s", T("range.invalid.version.constraint", spec))
		}

		var group rangeGroup
		for i := 0; i < len(tokens); i++ {
			// Hyphen range: "20.11 - 22.1".
			if i+1 < len(tokens) && tokens[i+1] == "-" {
				if i+2 >= len(tokens) {
					return versionRange{}, fmt.Errorf("%s", T("range.invalid.version.range", part))
				}
				pred, bases, err := hyphenRangePredicate(tokens[i], tokens[i+2])
				if err != nil {
					return versionRange{}, err
				}
				group = append(group, pred)
				result.preBases = append(result.preBases, bases...)
				i += 2
				continue
			}

			pred, base, err := constraintPredicate(tokens[i])
			if err != nil {
				return versionRange{}, err
			}
			group = append(group, pred)
			if base != nil {
				result.preBases = append(result.preBases, *base)
			}
		}
		result.groups = append(result.groups, group)
	}
	return result, nil
}

// splitConstraintTokens splits on whitespace and commas, and joins a lone
// operator with the following version (">= 20" becomes ">=20").
func splitConstraintTokens(s string) []string {
	raw := strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == ','
	})

	out := make([]string, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		token := raw[i]
		if isOperatorToken(token) {
			if i+1 < len(raw) {
				token += raw[i+1]
				i++
			}
		}
		out = append(out, token)
	}
	return out
}

func isOperatorToken(s string) bool {
	switch s {
	case ">", ">=", "<", "<=", "=", "==", "!=", "^", "~":
		return true
	default:
		return false
	}
}

func constraintPredicate(token string) (rangePredicate, *semVersion, error) {
	op, raw := splitConstraintOperator(token)
	if raw == "" {
		return nil, nil, fmt.Errorf("%s", T("range.invalid.version.constraint", token))
	}
	p, err := parsePartialVersion(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", T("range.invalid.version.constraint", token), err)
	}

	base := prereleaseBase(p)
	switch op {
	case "", "=", "==":
		return equalsPartial(p), base, nil
	case "!=":
		eq := equalsPartial(p)
		return func(v semVersion) bool { return !eq(v) }, base, nil
	case ">":
		return greaterPartial(p), base, nil
	case ">=":
		return greaterOrEqualPartial(p), base, nil
	case "<":
		return lessPartial(p), base, nil
	case "<=":
		return lessOrEqualPartial(p), base, nil
	case "^":
		return caretPartial(p), base, nil
	case "~":
		return tildePartial(p), base, nil
	default:
		return nil, nil, fmt.Errorf("%s", T("range.unsupported.version.operator", op))
	}
}

func prereleaseBase(p partialVersion) *semVersion {
	if p.Pre == "" {
		return nil
	}
	return &semVersion{Major: p.Major, Minor: p.Minor, Patch: p.Patch, Pre: p.Pre}
}

func splitConstraintOperator(token string) (op, rest string) {
	for _, candidate := range []string{">=", "<=", "!=", "==", ">", "<", "=", "^", "~"} {
		if strings.HasPrefix(token, candidate) {
			return candidate, strings.TrimSpace(token[len(candidate):])
		}
	}
	return "", strings.TrimSpace(token)
}

func parsePartialVersion(s string) (partialVersion, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if s == "" {
		return partialVersion{}, fmt.Errorf("%s", T("download.version.must.not.be.empty"))
	}

	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	core := s
	pre := ""
	if i := strings.IndexByte(core, '-'); i >= 0 {
		pre = core[i+1:]
		core = core[:i]
		if err := validatePrerelease(pre); err != nil {
			return partialVersion{}, err
		}
	}
	if core == "" {
		return partialVersion{}, fmt.Errorf("%s", T("download.version.must.not.be.empty"))
	}

	parts := strings.Split(core, ".")
	if len(parts) > 3 {
		return partialVersion{}, fmt.Errorf("%s", T("range.invalid.version", s))
	}

	var p partialVersion
	seenWildcard := false
	for i, part := range parts {
		if isWildcard(part) {
			seenWildcard = true
			for _, rest := range parts[i+1:] {
				if !isWildcard(rest) {
					return partialVersion{}, fmt.Errorf("%s", T("range.no.version.components.may.follow", s))
				}
			}
			break
		}
		if part == "" {
			return partialVersion{}, fmt.Errorf("%s", T("range.invalid.version", s))
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return partialVersion{}, fmt.Errorf("%s", T("range.invalid.version", s))
		}
		switch i {
		case 0:
			p.Major = n
		case 1:
			p.Minor = n
		case 2:
			p.Patch = n
		}
		p.Precision = i + 1
	}
	if seenWildcard && p.Precision == 0 {
		// "*", "x", "X": matches everything.
		p.Precision = 0
	}
	if pre != "" && p.Precision != 3 {
		return partialVersion{}, fmt.Errorf("%s", T("range.prerelease.versions.must.be.written", s))
	}
	p.Pre = pre
	return p, nil
}

func validatePrerelease(pre string) error {
	if pre == "" {
		return fmt.Errorf("%s", T("range.prerelease.identifier.must.not.be"))
	}
	for _, part := range strings.Split(pre, ".") {
		if part == "" {
			return fmt.Errorf("%s", T("range.invalid.prerelease.identifier", pre))
		}
		for _, r := range part {
			if !unicode.IsDigit(r) && !unicode.IsLetter(r) && r != '-' {
				return fmt.Errorf("%s", T("range.invalid.prerelease.identifier", pre))
			}
		}
	}
	return nil
}

func isWildcard(s string) bool {
	switch s {
	case "*", "x", "X":
		return true
	default:
		return false
	}
}

func parseInstalledVersion(s string) (semVersion, error) {
	p, err := parsePartialVersion(s)
	if err != nil {
		return semVersion{}, err
	}
	if p.Precision == 0 {
		return semVersion{}, fmt.Errorf("%s", T("range.invalid.installed.version", s))
	}
	return semVersion{Major: p.Major, Minor: p.Minor, Patch: p.Patch, Pre: p.Pre}, nil
}

func (p partialVersion) lower() semVersion {
	return semVersion{Major: p.Major, Minor: p.Minor, Patch: p.Patch, Pre: p.Pre}
}

// upper returns the first version after the partial range. For example:
// 26 -> 27.0.0, 26.5 -> 26.6.0, 26.5.* -> 26.6.0.
func (p partialVersion) upper() semVersion {
	switch p.Precision {
	case 0:
		return semVersion{}
	case 1:
		return semVersion{Major: p.Major + 1}
	case 2:
		return semVersion{Major: p.Major, Minor: p.Minor + 1}
	default:
		return semVersion{Major: p.Major, Minor: p.Minor, Patch: p.Patch + 1}
	}
}

func equalsPartial(p partialVersion) rangePredicate {
	if p.Precision == 0 {
		return func(semVersion) bool { return true }
	}
	low := p.lower()
	if p.Precision == 3 {
		return func(v semVersion) bool { return compareSemVersion(v, low) == 0 }
	}
	high := p.upper()
	return func(v semVersion) bool {
		return compareSemVersion(v, low) >= 0 && compareSemVersion(v, high) < 0
	}
}

func greaterPartial(p partialVersion) rangePredicate {
	if p.Precision == 0 {
		return func(semVersion) bool { return false }
	}
	if p.Precision == 3 {
		low := p.lower()
		return func(v semVersion) bool { return compareSemVersion(v, low) > 0 }
	}
	high := p.upper()
	return func(v semVersion) bool { return compareSemVersion(v, high) >= 0 }
}

func greaterOrEqualPartial(p partialVersion) rangePredicate {
	if p.Precision == 0 {
		return func(semVersion) bool { return true }
	}
	low := p.lower()
	return func(v semVersion) bool { return compareSemVersion(v, low) >= 0 }
}

func lessPartial(p partialVersion) rangePredicate {
	if p.Precision == 0 {
		return func(semVersion) bool { return false }
	}
	low := p.lower()
	return func(v semVersion) bool { return compareSemVersion(v, low) < 0 }
}

func lessOrEqualPartial(p partialVersion) rangePredicate {
	if p.Precision == 0 {
		return func(semVersion) bool { return true }
	}
	if p.Precision == 3 {
		high := p.lower()
		return func(v semVersion) bool { return compareSemVersion(v, high) <= 0 }
	}
	high := p.upper()
	return func(v semVersion) bool { return compareSemVersion(v, high) < 0 }
}

func caretPartial(p partialVersion) rangePredicate {
	if p.Precision == 0 {
		return func(semVersion) bool { return true }
	}
	low := p.lower()

	var high semVersion
	switch {
	case p.Major > 0:
		high = semVersion{Major: p.Major + 1}
	case p.Precision == 1:
		high = semVersion{Major: 1}
	case p.Minor > 0:
		high = semVersion{Minor: p.Minor + 1}
	case p.Precision == 2:
		high = semVersion{Minor: 1}
	default:
		high = semVersion{Patch: p.Patch + 1}
	}

	return func(v semVersion) bool {
		return compareSemVersion(v, low) >= 0 && compareSemVersion(v, high) < 0
	}
}

func tildePartial(p partialVersion) rangePredicate {
	if p.Precision == 0 {
		return func(semVersion) bool { return true }
	}
	low := p.lower()

	var high semVersion
	if p.Precision == 1 {
		high = semVersion{Major: p.Major + 1}
	} else {
		high = semVersion{Major: p.Major, Minor: p.Minor + 1}
	}

	return func(v semVersion) bool {
		return compareSemVersion(v, low) >= 0 && compareSemVersion(v, high) < 0
	}
}

func hyphenRangePredicate(lowToken, highToken string) (rangePredicate, []semVersion, error) {
	low, err := parsePartialVersion(lowToken)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", T("range.invalid.range.start", lowToken), err)
	}
	high, err := parsePartialVersion(highToken)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", T("range.invalid.range.end", highToken), err)
	}

	var bases []semVersion
	if base := prereleaseBase(low); base != nil {
		bases = append(bases, *base)
	}
	if base := prereleaseBase(high); base != nil {
		bases = append(bases, *base)
	}

	hasLow := low.Precision > 0
	lowBound := low.lower()
	hasHigh := high.Precision > 0
	highInclusive := high.Precision == 3
	highBound := high.lower()
	highUpper := high.upper()

	return func(v semVersion) bool {
		if hasLow && compareSemVersion(v, lowBound) < 0 {
			return false
		}
		if !hasHigh {
			return true
		}
		if highInclusive {
			return compareSemVersion(v, highBound) <= 0
		}
		return compareSemVersion(v, highUpper) < 0
	}, bases, nil
}

func compareSemVersion(a, b semVersion) int {
	if c := cmpInt(a.Major, b.Major); c != 0 {
		return c
	}
	if c := cmpInt(a.Minor, b.Minor); c != 0 {
		return c
	}
	if c := cmpInt(a.Patch, b.Patch); c != 0 {
		return c
	}
	return comparePrerelease(a.Pre, b.Pre)
}

func comparePrerelease(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}

	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")
	for i := 0; i < len(aParts) && i < len(bParts); i++ {
		cmp, ok := comparePrereleasePart(aParts[i], bParts[i])
		if ok {
			if cmp != 0 {
				return cmp
			}
			continue
		}
		if c := strings.Compare(aParts[i], bParts[i]); c != 0 {
			return c
		}
	}
	return cmpInt(len(aParts), len(bParts))
}

func comparePrereleasePart(a, b string) (int, bool) {
	an, aerr := strconv.Atoi(a)
	bn, berr := strconv.Atoi(b)
	switch {
	case aerr == nil && berr == nil:
		return cmpInt(an, bn), true
	case aerr == nil:
		return -1, true // numeric identifiers sort before alphanumeric
	case berr == nil:
		return 1, true
	default:
		return 0, false
	}
}
