// Package auth defines the boundary between an account provider and the
// launcher. A local demo identity never grants a Minecraft entitlement.
package auth

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"regexp"
	"strconv"
)

var (
	ErrNickname = errors.New("use 3 to 16 letters A-Z, digits or underscores for the demo nickname")
	nickname    = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)
)

// Only the launch engine may read the game credential. No user-supplied
// profile, nickname or local account record is evidence of ownership.
type Identity struct {
	Name, UUID string
	Demo       bool
	XUID       string
	access     Secret
}

func (i Identity) String() string   { return "[player]" }
func (i Identity) GoString() string { return i.String() }
func (i Identity) Access() string   { return i.access.Value() }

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

// ClientID is the public client registration for CRAFTMIND nova.
const ClientID = "7175dc0e-a018-43c7-b826-89ee86bb0c4f"

// Secret deliberately has no public fields. Neither JSON encoders nor
// ordinary formatting of an enclosing struct may expose the credential.
type Secret struct{ raw string }

func Sensitive(s string) Secret               { return Secret{raw: s} }
func (s Secret) Value() string                { return s.raw }
func (s Secret) Empty() bool                  { return s.raw == "" }
func (s Secret) String() string               { return "[redacted]" }
func (s Secret) GoString() string             { return s.String() }
func (s Secret) MarshalJSON() ([]byte, error) { return []byte("null"), nil }

type License string

const (
	Owned        License = "owned"
	Subscription License = "subscription"
	Missing      License = "missing"
)

type Texture struct {
	URL     string
	Variant string `json:",omitempty"`
}
type Profile struct {
	UUID, Name string
	Skin, Cape Texture
}

var uuid = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Legacy Java profiles can predate the current three-character minimum.
// Only an existing service profile can supply one of these short names.
var profileName = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)

func ValidUUID(s string) bool { return uuid.MatchString(s) && s != "00000000000000000000000000000000" }
func ValidXUID(s string) bool {
	if s == "" || len(s) > 20 || s[0] == '0' {
		return false
	}
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil
}
func (p Profile) Valid() bool { return ValidUUID(p.UUID) && profileName.MatchString(p.Name) }

// A caller must obtain a live Minecraft entitlement and the matching Java
// profile. No Xbox or Microsoft credential is ever passed to the game.
func Online(p Profile, license License, id string, token Secret) (Identity, error) {
	if license != Owned && license != Subscription {
		return Identity{}, ErrLicense
	}
	if !p.Valid() {
		return Identity{}, ErrProfile
	}
	if !ValidXUID(id) || !ValidToken(token.Value()) {
		return Identity{}, ErrSession
	}
	return Identity{Name: p.Name, UUID: p.UUID, XUID: id, access: token}, nil
}

type ProviderFunc func(context.Context) (Identity, error)

func (f ProviderFunc) Identity(ctx context.Context) (Identity, error) { return f(ctx) }

type CredentialVault interface {
	Load(context.Context, string) (Secret, error)
	Save(context.Context, string, Secret) error
	Delete(context.Context, string) error
}
