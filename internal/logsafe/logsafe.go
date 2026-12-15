// Package logsafe filters untrusted process output before it reaches Nova's
// local console or its own log file. It never rewrites Minecraft's logs.
package logsafe

import (
	"os"
	"regexp"
	"strings"
	"unicode"
)

var (
	secret = regexp.MustCompile(`(?i)(authorization|bearer[ \t]+|access[_-]?token|refresh[_-]?token|id[_-]?token|client[_-]?secret|auth[_-]?session|password|xbl3\.0|[?&](code|key|token|sig)=|eyJ[a-z0-9_-]{8,}\.)`)
	home   = regexp.MustCompile(`(?i)([a-z]:[\\/]users[\\/]|/(home|users)/)[^\\/\r\n]+`)
	ansi   = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")
)

type Filter struct{ paths *strings.Replacer }

func New(paths ...string) Filter {
	var pairs []string
	if dir, err := os.UserHomeDir(); err == nil {
		paths = append(paths, dir)
	}
	for _, p := range paths {
		if len(p) > 2 {
			pairs = append(pairs, p, "[local]", strings.ReplaceAll(p, `\`, "/"), "[local]")
		}
	}
	return Filter{strings.NewReplacer(pairs...)}
}

func (f Filter) Line(s string) string {
	s = ansi.ReplaceAllString(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\t' {
			return -1
		}
		return r
	}, s)
	if secret.MatchString(s) {
		return "[sensitive output hidden]"
	}
	if f.paths != nil {
		s = f.paths.Replace(s)
	}
	return home.ReplaceAllString(s, "[home]")
}
