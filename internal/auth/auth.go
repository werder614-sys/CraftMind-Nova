// Package auth defines the boundary between an account provider and the
// launcher. A local demo identity never grants a Minecraft entitlement.
package auth

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"regexp"
)

var (
	ErrApprovalPending = errors.New("Microsoft sign-in is unavailable pending Minecraft Services API approval")
	ErrNickname        = errors.New("use 3 to 16 letters A-Z, digits or underscores for the demo nickname")
	nickname           = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)
)

// Identity intentionally contains no credentials. Keep access and refresh
// tokens out of the web API, instance records, diagnostics and command previews.
type Identity struct {
	Name, UUID string
	Demo       bool
}

type Provider interface {
	Identity(context.Context) (Identity, error)
}

type Demo struct{ Nickname string }

func (d Demo) Identity(ctx context.Context) (Identity, error) {
	if err := ctx.Err(); err != nil {
		return Identity{}, err
	}
	if !nickname.MatchString(d.Nickname) {
		return Identity{}, ErrNickname
	}
	// Match Java's nameUUIDFromBytes for offline names. This is a local
	// identifier, not authentication or a substitute for an online profile.
	id := md5.Sum([]byte("OfflinePlayer:" + d.Nickname))
	id[6] = (id[6] & 0x0f) | 0x30
	id[8] = (id[8] & 0x3f) | 0x80
	return Identity{Name: d.Nickname, UUID: hex.EncodeToString(id[:]), Demo: true}, nil
}

// Microsoft must stay closed until the registered application is approved.
// In particular, a failed sign-in must never fall back to another identity.
type Microsoft struct{}

func (Microsoft) Identity(ctx context.Context) (Identity, error) {
	if err := ctx.Err(); err != nil {
		return Identity{}, err
	}
	return Identity{}, ErrApprovalPending
}

// These boundaries describe the future Microsoft provider. No concrete
// transport, file-based token store or alternate client registration is used.
type MicrosoftServices interface {
	AuthorizePKCE(ctx context.Context) (access, refresh []byte, err error)
	Refresh(ctx context.Context, refresh []byte) (access, nextRefresh []byte, err error)
	XboxLive(ctx context.Context, access []byte) (xbox []byte, err error)
	XSTS(ctx context.Context, xbox []byte) (xsts []byte, userHash string, err error)
	Minecraft(ctx context.Context, xsts []byte, userHash string) (token []byte, err error)
	OwnsGame(ctx context.Context, token []byte) (bool, error)
	Profile(ctx context.Context, token []byte) (name, uuid string, err error)
}

// CredentialVault is for OS-backed refresh token storage only.
type CredentialVault interface {
	Load(context.Context, string) ([]byte, error)
	Save(context.Context, string, []byte) error
	Delete(context.Context, string) error
}
