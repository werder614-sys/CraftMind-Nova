package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestLocalDemo(t *testing.T) {
	for _, name := range []string{"", "x", "a b", "--demo", "Имя", "a/b", "12345678901234567"} {
		if _, err := (Demo{name}).Identity(t.Context()); !errors.Is(err, ErrNickname) {
			t.Fatal(name, err)
		}
	}
	id, err := (Demo{"Steve"}).Identity(t.Context())
	if err != nil || !id.Demo || id.Name != "Steve" || id.UUID != "5627dd98e6be3c21b8a8e92344183641" {
		t.Fatal(id, err)
	}
	if _, err := (Demo{"A_9"}).Identity(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestIdentityBoundary(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (Demo{"Nova"}).Identity(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	p := Profile{Name: "Example", UUID: "0123456789abcdef0123456789abcdef"}
	key := Sensitive("unit-test-credential")
	if _, err := Online(p, Missing, "123", key); !errors.Is(err, ErrLicense) {
		t.Fatal(err)
	}
	if _, err := Online(Profile{}, Subscription, "123", key); !errors.Is(err, ErrProfile) {
		t.Fatal(err)
	}
	if _, err := Online(p, Owned, "", key); !errors.Is(err, ErrSession) {
		t.Fatal(err)
	}
	a, err := Online(p, Owned, "123", key)
	if err != nil || a.Demo || a.Access() != key.Value() {
		t.Fatal("identity")
	}
	for _, v := range []any{a, key} {
		b, _ := json.Marshal(v)
		if strings.Contains(string(b)+fmt.Sprintf("%v %+v %#v", v, v, v), key.Value()) {
			t.Fatal("secret in diagnostics")
		}
	}
}

func TestOnlineProfileAndXboxIdentifiers(t *testing.T) {
	p := Profile{Name: "Ab", UUID: "11111111111111111111111111111111"}
	if _, err := Online(p, Owned, "18446744073709551615", Sensitive("sample")); err != nil {
		t.Fatal("existing short name or unsigned XUID", err)
	}
	for _, id := range []string{"", "0", "0123", "-1", "+9", "a", "18446744073709551616"} {
		if _, err := Online(p, Owned, id, Sensitive("sample")); err != ErrSession {
			t.Fatal("invalid XUID accepted")
		}
	}
	for _, value := range []string{"", "abc\ndef", "@file", "invalid argument"} {
		if _, err := Online(p, Owned, "123", Sensitive(value)); err != ErrSession {
			t.Fatal("invalid token accepted")
		}
	}
}
