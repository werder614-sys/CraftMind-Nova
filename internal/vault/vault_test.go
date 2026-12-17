package vault

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"

	"craftmind.local/nova/internal/auth"
	"github.com/zalando/go-keyring"
)

func roundTrip(t *testing.T, v Vault) {
	t.Helper()
	var idBytes [16]byte
	rand.Read(idBytes[:])
	id := hex.EncodeToString(idBytes[:])
	t.Cleanup(func() {
		if err := v.Delete(context.Background(), id); err != nil {
			t.Error("could not remove test item")
		}
	})
	for range 2 {
		s := auth.Sensitive(rand.Text())
		if err := v.Save(t.Context(), id, s); err != nil {
			t.Fatal(err)
		}
		got, err := v.Load(t.Context(), id)
		if err != nil || got != s {
			t.Fatal("vault returned unexpected value", err)
		}
	}
	if err := v.Delete(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Load(t.Context(), id); err != auth.ErrSession {
		t.Fatal("deletion", err)
	}
}
func TestKeyring(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	roundTrip(t, System())
}
func TestNativeVault(t *testing.T) {
	if os.Getenv("NOVA_TEST_OS_VAULT") != "1" {
		t.Skip("requires a disposable OS keychain")
	}
	roundTrip(t, Vault{service: "CraftMind.Nova.Tests." + rand.Text()})
}
