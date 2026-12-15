package logsafe

import (
	"strings"
	"testing"
)

func TestRedaction(t *testing.T) {
	f := New("/test/personal")
	for _, line := range []string{"--accessToken personal", "Authorization: Bearer personal", "https://example.org/a?key=personal", "refresh_token: personal", "C:\\Users\\personal\\app.log", "/home/personal/game", "/test/personal/game", "XBL3.0 x=personal"} {
		if strings.Contains(f.Line(line), "personal") {
			t.Fatal(line)
		}
	}
	if got := f.Line("\x1b[32mready\x1b[0m\r"); got != "ready" {
		t.Fatal(got)
	}
}
