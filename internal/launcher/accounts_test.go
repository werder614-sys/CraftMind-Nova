package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"

	"craftmind.local/nova/internal/accounts"
	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/auth/microsoft"
	"craftmind.local/nova/internal/vault"
)

func TestAccountCancellationAndLifetime(t *testing.T) {
	for _, closeWindow := range []bool{false, true} {
		opened := make(chan string, 1)
		manager, err := accounts.Open(t.TempDir(), vault.System(), microsoft.Client{Open: func(raw string) error {
			u, _ := url.Parse(raw)
			opened <- u.Query().Get("state")
			return nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		_, request := testService(t)
		s := NewWithAccounts(request.Root, manager, nil)
		events := make(chan AccountStatus, 20)
		stopped := make(chan bool, 1)
		go func() { s.WatchAccounts(func(v AccountStatus) { events <- v }); stopped <- true }()
		if err := s.AccountAction("login", ""); err != nil {
			t.Fatal(err)
		}
		state := receive(t, opened)
		if state == "" {
			t.Fatal("missing callback state")
		}
		busy := s.Accounts()
		if !busy.Busy || busy.Stage != "browser" || s.AccountAction("select", "") == nil || s.Install(request) == nil || s.CancelAccount(busy.ID+1) == nil {
			t.Fatal("operation gate")
		}
		if closeWindow {
			s.Close()
		} else {
			if err := s.CancelAccount(busy.ID); err != nil {
				t.Fatal(err)
			}
			for {
				event := receive(t, events)
				b, _ := json.Marshal(event)
				if strings.Contains(string(b), state) || strings.Contains(string(b), "localhost") {
					t.Fatal("private callback in event")
				}
				if !event.Busy {
					if event.Code != string(auth.ErrCanceled) || event.Error == "" || event.Revision <= busy.Revision {
						t.Fatal("missing cancellation")
					}
					break
				}
			}
			s.Close()
		}
		s.Wait()
		receive(t, stopped)
		if s.Accounts().Busy || s.Accounts().View.Verified || s.AccountAction("login", "") == nil {
			t.Fatal("operation after close")
		}
	}
}
func TestAccountSelectionIsEnforcedByGo(t *testing.T) {
	s, req := testService(t)
	r := installed(t, req)
	r.Nickname = ""
	r.AccountID = "11111111111111111111111111111111"
	if err := s.Launch(r, false); !errors.Is(err, auth.ErrAccountMismatch) {
		t.Fatal(err)
	}
	s.accounts.status.View.Active = r.AccountID
	r.AccountID = ""
	r.Nickname = "Demo"
	if err := s.Launch(r, false); !errors.Is(err, auth.ErrAccountMismatch) {
		t.Fatal("implicit fallback", err)
	}
	for _, err := range []error{auth.ErrVault, auth.ErrSession, auth.ErrLicense, auth.ErrProfile, auth.ErrXboxChild, auth.ErrMicrosoftDown, auth.ErrXboxDown, auth.ErrMinecraftDown, context.Canceled} {
		if got := userError(err); got == "" || got == err.Error() {
			t.Fatal("missing message", err)
		}
	}
}
