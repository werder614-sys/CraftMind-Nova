package vault

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"strings"
	"testing"

	"craftmind.local/nova/internal/auth"
	"github.com/zalando/go-keyring"
)

func roundTrip(t *testing.T, v Vault, restart bool) {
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
		if restart {
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			// Share only the disposable lookup key and a one-way check.
			digest := sha256.Sum256([]byte(s.Value()))
			cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestVaultAfterRestart$", "-test.timeout=10s")
			cmd.Env = append(os.Environ(), "NOVA_TEST_VAULT_NAME="+v.service,
				"NOVA_TEST_VAULT_ID="+id, "NOVA_TEST_VAULT_SHA="+hex.EncodeToString(digest[:]))
			if err := cmd.Run(); err != nil {
				t.Fatal("reading the credential from another process failed", err)
			}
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
	roundTrip(t, System(), false)
}
func TestNativeVault(t *testing.T) {
	if os.Getenv("NOVA_TEST_OS_VAULT") != "1" {
		t.Skip("requires a disposable OS keychain")
	}
	roundTrip(t, Vault{service: "CraftMind.Nova.Tests." + rand.Text()}, true)
	t.Log("A fresh process recovered each disposable credential before deletion")
}

func TestVaultAfterRestart(t *testing.T) {
	service := os.Getenv("NOVA_TEST_VAULT_NAME")
	if os.Getenv("NOVA_TEST_OS_VAULT") != "1" || !strings.HasPrefix(service, "CraftMind.Nova.Tests.") {
		t.Skip("only runs as a child of TestNativeVault")
	}
	s, err := (Vault{service: service}).Load(t.Context(), os.Getenv("NOVA_TEST_VAULT_ID"))
	digest := sha256.Sum256([]byte(s.Value()))
	if err != nil || hex.EncodeToString(digest[:]) != os.Getenv("NOVA_TEST_VAULT_SHA") {
		t.Fatal("wrong value after restart")
	}
}
