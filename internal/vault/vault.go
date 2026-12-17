// Package vault stores only Microsoft refresh tokens in the signed-in OS
// user's credential store. There is deliberately no filesystem fallback.
package vault

import (
	"context"
	"errors"

	"craftmind.local/nova/internal/auth"
	"github.com/zalando/go-keyring"
)

type Vault struct{ service string }

func System() Vault { return Vault{service: "CraftMind.Nova.Microsoft." + auth.ClientID} }

var _ auth.CredentialVault = Vault{}

func (v Vault) Load(ctx context.Context, id string) (auth.Secret, error) {
	if err := ctx.Err(); err != nil {
		return auth.Secret{}, err
	}
	if !auth.ValidUUID(id) {
		return auth.Secret{}, auth.ErrSession
	}
	value, err := keyring.Get(v.service, id)
	if errors.Is(err, keyring.ErrNotFound) {
		return auth.Secret{}, auth.ErrSession
	}
	if err != nil || !auth.ValidToken(value) {
		return auth.Secret{}, auth.ErrVault
	}
	return auth.Sensitive(value), nil
}
func (v Vault) Save(ctx context.Context, id string, refresh auth.Secret) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !auth.ValidUUID(id) || !auth.ValidToken(refresh.Value()) {
		return auth.ErrVault
	}
	if err := keyring.Set(v.service, id, refresh.Value()); err != nil {
		return auth.ErrVault
	}
	return nil
}
func (v Vault) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !auth.ValidUUID(id) {
		return auth.ErrSession
	}
	if err := keyring.Delete(v.service, id); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return auth.ErrVault
	}
	return nil
}
