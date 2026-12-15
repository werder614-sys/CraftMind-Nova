package auth

import (
	"context"
	"errors"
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

func TestMicrosoftUnavailable(t *testing.T) {
	var provider Provider = Microsoft{}
	id, err := provider.Identity(t.Context())
	if !errors.Is(err, ErrApprovalPending) || id != (Identity{}) {
		t.Fatal(id, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, p := range []Provider{provider, Demo{"Nova"}} {
		if _, err := p.Identity(ctx); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}
