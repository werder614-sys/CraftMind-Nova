package launch

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/auth"
)

func TestVerifiedIdentityForEachLoader(t *testing.T) {
	for _, kind := range []string{"vanilla", "fabric", "forge", "neoforge", "quilt"} {
		t.Run(kind, func(t *testing.T) {
			profile := auth.Profile{Name: "SampleUser", UUID: "0123456789abcdef0123456789abcdef"}
			token := auth.Sensitive("local-opaque-credential")
			player, err := auth.Online(profile, auth.Owned, "123456", token)
			if err != nil {
				t.Fatal(err)
			}
			g := testGame(t, kind)
			for _, arg := range []string{"--clientId", "${clientid}", "--xuid", "${auth_xuid}", "--userType", "${user_type}"} {
				b, _ := json.Marshal(arg)
				g.Profile.Arguments.Game = append(g.Profile.Arguments.Game, b)
			}
			prepared, _, err := commandArgs(g, "base", "temp", player, 4096, install.Host())
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.Join(prepared, " "), token.Value()) {
				t.Fatal("secret in prepared arguments")
			}
			dir := t.TempDir()
			for _, shorten := range []bool{false, true} {
				args := prepared
				if shorten {
					args, err = shortenClasspath(dir, args, g.Profile.MainClass)
					if err != nil {
						t.Fatal(err)
					}
					data, err := os.ReadFile(filepath.Join(dir, "launch.args"))
					if err != nil || strings.Contains(string(data), token.Value()) || strings.Contains(string(data), "--accessToken") || !strings.Contains(string(data), "-cp") {
						t.Fatal("unsafe JVM response file")
					}
				}
				c := Client{Info: Info{Online: true}, access: token, args: args}
				final, err := c.processArgs()
				if err != nil {
					t.Fatal(err)
				}
				for _, bad := range []string{"--demo", "--disableChat", "--disableMultiplayer"} {
					if slices.Contains(final, bad) {
						t.Fatal("demo flag in licensed session")
					}
				}
				for opt, want := range map[string]string{"--accessToken": token.Value(), "--username": profile.Name, "--uuid": profile.UUID, "--clientId": auth.ClientID, "--xuid": "123456", "--userType": "msa"} {
					i := slices.Index(final, opt)
					if i < 0 || i+1 >= len(final) || final[i+1] != want {
						t.Fatal("missing or wrong argument", opt)
					}
				}
				data, _ := json.Marshal(c)
				if strings.Contains(string(data), token.Value()) || slices.Contains(c.args, token.Value()) {
					t.Fatal("secret in client metadata")
				}
			}
			g.Profile.Arguments.Game = append(g.Profile.Arguments.Game, json.RawMessage(`"--demo"`))
			if _, _, err := commandArgs(g, "base", "temp", player, 4096, install.Host()); err == nil {
				t.Fatal("forced demo")
			}
		})
	}
}
func TestOnlineDoesNotAcceptNicknameOrDefaultProvider(t *testing.T) {
	req := Request{AccountID: "0123456789abcdef0123456789abcdef", Nickname: "Demo", MemoryMiB: 1024}
	if err := req.Validate(); err != auth.ErrAccountMismatch {
		t.Fatal(err)
	}
	req.Nickname = ""
	if _, err := Prepare(t.Context(), req, nil); err != auth.ErrSession {
		t.Fatal(err)
	}
	c := Client{Info: Info{Online: true}, args: []string{"--accessToken", ""}}
	if _, err := c.processArgs(); err != auth.ErrSession {
		t.Fatal("missing game token")
	}
}

func TestSignedInProcessLogFiltering(t *testing.T) {
	c := testClient(t, "credential")
	c.Info.Online = true
	c.access = auth.Sensitive("opaque-unit-value")
	c.args = slices.Insert(c.args, len(c.args)-2, "--accessToken", "")
	var lines []string
	got, err := c.Run(context.Background(), func(e Event) { lines = append(lines, e.Line) })
	if err != nil || got.ExitCode != 0 {
		t.Fatal("helper process", err)
	}
	raw, err := c.root.ReadFile(got.Log)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{string(raw), strings.Join(lines, " ")} {
		if strings.Contains(value, c.access.Value()) || !strings.Contains(value, "Microsoft") || !strings.Contains(value, "child received credential") || !strings.Contains(value, "[sensitive output hidden]") {
			t.Fatal("console filtering")
		}
	}
}
