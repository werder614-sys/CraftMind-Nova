package collection

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
)

var numeric = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)

// Only compare explicitly numeric releases. Reject unsupported constraints.
func inRange(value, spec string) bool {
	spec = strings.TrimSpace(spec)
	if spec == "" || spec == "*" {
		return true
	}
	if !numeric.MatchString(value) {
		return false
	}
	if len(spec) < 2 && !numeric.MatchString(spec) {
		return value == spec
	}
	if strings.HasPrefix(spec, "[") || strings.HasPrefix(spec, "(") {
		a, b, ok := strings.Cut(spec[1:len(spec)-1], ",")
		if !ok {
			return false
		}
		lower, upper := ">", "<"
		if spec[0] == '[' {
			lower = ">="
		}
		if strings.HasSuffix(spec, "]") {
			upper = "<="
		} else if !strings.HasSuffix(spec, ")") {
			return false
		}
		return (a == "" || inRange(value, lower+strings.TrimSpace(a))) && (b == "" || inRange(value, upper+strings.TrimSpace(b)))
	}
	for _, part := range strings.Fields(spec) {
		v := strings.TrimLeft(part, "<=>")
		if !numeric.MatchString(v) {
			return false
		}
		a, b := strings.Split(value, "."), strings.Split(v, ".")
		c := 0
		for i := 0; i < max(len(a), len(b)); i++ {
			var x, y uint64
			var err error
			if i < len(a) {
				x, err = strconv.ParseUint(a[i], 10, 64)
				if err != nil {
					return false
				}
			}
			if i < len(b) {
				y, err = strconv.ParseUint(b[i], 10, 64)
				if err != nil {
					return false
				}
			}
			c = cmp.Compare(x, y)
			if c != 0 {
				break
			}
		}
		switch strings.TrimSuffix(part, v) {
		case "=", "":
			if c != 0 {
				return false
			}
		case ">":
			if c <= 0 {
				return false
			}
		case ">=":
			if c < 0 {
				return false
			}
		case "<":
			if c >= 0 {
				return false
			}
		case "<=":
			if c > 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}
