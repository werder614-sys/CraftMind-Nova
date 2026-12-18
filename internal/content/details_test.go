package content

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSafeMarkdown(t *testing.T) {
	parts, e := formatted("# Title\n\n| key | value |\n|---|---|\n| a | b |\n\n[doc](https://example.org) ![image](https://cdn.modrinth.com/p.png)\n\n<script>alert(1)</script>\n\n<img onerror='bad()' src=x>\n\n[bad](javascript:alert(1)) ![x](https://evil.example/x)")
	if e != nil {
		t.Fatal(e)
	}
	data, _ := json.Marshal(parts)
	s := string(data)
	for _, x := range []string{"script", "onerror", "alert(", "evil.example"} {
		if strings.Contains(s, x) {
			t.Fatal(s)
		}
	}
	for _, x := range []string{"table", "https://example.org", "https://cdn.modrinth.com/p.png"} {
		if !strings.Contains(s, x) {
			t.Fatal(s)
		}
	}
}
