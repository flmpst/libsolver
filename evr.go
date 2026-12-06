package libsolver

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type evr struct {
	epoch   int
	version string
	release string
}

func parseEVR(s string) evr {
	var e evr
	if idx := strings.Index(s, ":"); idx >= 0 {
		e.epoch, _ = strconv.Atoi(s[:idx])
		s = s[idx+1:]
	}
	if idx := strings.LastIndex(s, "-"); idx >= 0 {
		e.version = s[:idx]
		e.release = s[idx+1:]
	} else {
		e.version = s
	}
	return e
}

func tokenize(s string) []string {
	var out []string
	var buf strings.Builder
	prevKind := 0

	flush := func() {
		if buf.Len() > 0 {
			out = append(out, buf.String())
			buf.Reset()
		}
	}

	for _, r := range s {
		switch {
		case r == '~':
			flush()
			out = append(out, "~")
			prevKind = 3
		case r == '.' || r == '_' || r == '-':
			flush()
			prevKind = 0
		case unicode.IsDigit(r):
			if prevKind != 1 {
				flush()
			}
			buf.WriteRune(r)
			prevKind = 1
		default:
			if prevKind != 2 {
				flush()
			}
			buf.WriteRune(r)
			prevKind = 2
		}
	}
	flush()
	return out
}

func compareSegments(a, b []string) int {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		var ta, tb string
		if i < len(a) {
			ta = a[i]
		}
		if i < len(b) {
			tb = b[i]
		}
		if ta == "~" && tb != "~" {
			return -1
		}
		if ta != "~" && tb == "~" {
			return 1
		}
		if ta == "~" && tb == "~" {
			continue
		}
		if ta == "" {
			if len(tb) > 0 && unicode.IsDigit(rune(tb[0])) {
				return -1
			}
			return -1
		}
		if tb == "" {
			if len(ta) > 0 && unicode.IsDigit(rune(ta[0])) {
				return 1
			}
			return 1
		}
		aIsDigit := unicode.IsDigit(rune(ta[0]))
		bIsDigit := unicode.IsDigit(rune(tb[0]))
		if aIsDigit && bIsDigit {
			ta = strings.TrimLeft(ta, "0")
			tb = strings.TrimLeft(tb, "0")
			if ta == "" {
				ta = "0"
			}
			if tb == "" {
				tb = "0"
			}
			if len(ta) != len(tb) {
				if len(ta) > len(tb) {
					return 1
				}
				return -1
			}
			if ta > tb {
				return 1
			}
			if ta < tb {
				return -1
			}
			continue
		}
		if aIsDigit && !bIsDigit {
			return 1
		}
		if !aIsDigit && bIsDigit {
			return -1
		}
		if ta > tb {
			return 1
		}
		if ta < tb {
			return -1
		}
	}
	return 0
}

func CompareEVR(vA, vB string) int {
	a, b := parseEVR(vA), parseEVR(vB)
	if a.epoch != b.epoch {
		if a.epoch > b.epoch {
			return 1
		}
		return -1
	}
	if c := compareSegments(tokenize(a.version), tokenize(b.version)); c != 0 {
		return c
	}
	return compareSegments(tokenize(a.release), tokenize(b.release))
}

func matchConstraint(pkgVer, constraintStr string) bool {
	if constraintStr == "" {
		return true
	}
	re := regexp.MustCompile(`([<>=!]{1,2})\s*([^\s,]+)`)
	matches := re.FindAllStringSubmatch(constraintStr, -1)
	if len(matches) == 0 {
		return CompareEVR(pkgVer, constraintStr) >= 0
	}
	for _, m := range matches {
		op, ver := m[1], m[2]
		c := CompareEVR(pkgVer, ver)
		ok := false
		switch op {
		case "==", "=":
			ok = c == 0
		case "!=":
			ok = c != 0
		case ">":
			ok = c > 0
		case "<":
			ok = c < 0
		case ">=":
			ok = c >= 0
		case "<=":
			ok = c <= 0
		}
		if !ok {
			return false
		}
	}
	return true
}

func SatisfiesDependency(pkg Package, depName string, constraint string) bool {
	if pkg.Name == depName {
		return matchConstraint(pkg.Version, constraint)
	}
	if provVers, ok := pkg.Provides[depName]; ok {
		if len(provVers) == 0 && constraint == "" {
			return true
		}
		for _, pv := range provVers {
			if matchConstraint(pv, constraint) {
				return true
			}
		}
	}
	return false
}
