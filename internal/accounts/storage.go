// Package accounts manages Minecraft profiles and the selected desktop
// session separately from shared game data and instance records.
package accounts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/auth/minecraft"
	"craftmind.local/nova/internal/skin"
)

const filename = "accounts.json"
const maxIndex = 4 << 20

// Account is an allowlist of display metadata. It is the only persisted
// representation and never authorizes play.
type Account struct {
	Profile  auth.Profile
	License  auth.License
	Avatar   skin.Icon
	SignedIn bool
}
type State struct {
	Active   string // empty means the explicit demo selection
	Accounts []Account
}

func (s State) find(id string) int {
	return slices.IndexFunc(s.Accounts, func(a Account) bool { return a.Profile.UUID == id })
}
func (s State) clone() State { return State{Active: s.Active, Accounts: slices.Clone(s.Accounts)} }

func Directory() (string, error) {
	var dir string
	if runtime.GOOS == "windows" {
		dir = os.Getenv("LOCALAPPDATA")
	}
	if !filepath.IsAbs(dir) {
		var err error
		dir, err = os.UserConfigDir()
		if err != nil || !filepath.IsAbs(dir) {
			return "", auth.ErrStorage
		}
	}
	return filepath.Join(dir, "Craftmind", "Nova"), nil
}

type store struct {
	dir   string
	stamp [32]byte
}

// Rotation can change a credential without changing accounts.json. Serialize
// vault and metadata transactions across launcher processes, including when
// both have identical snapshots. Never unlink the lock file while in use.
func (s *store) begin(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if os.MkdirAll(s.dir, 0700) != nil {
		return nil, auth.ErrStorage
	}
	f, err := os.OpenFile(filepath.Join(s.dir, ".accounts.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, auth.ErrStorage
	}
	if err := lockIndex(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	done := func() {
		unlockIndex(f)
		_ = f.Close()
	}
	if err := s.current(); err != nil {
		done()
		return nil, err
	}
	return done, nil
}

func (s *store) read() ([]byte, error) {
	f, err := os.Open(filepath.Join(s.dir, filename))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, auth.ErrStorage
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return nil, auth.ErrStorage
	}
	data, err := io.ReadAll(io.LimitReader(f, maxIndex+1))
	if err != nil || len(data) == 0 || len(data) > maxIndex {
		return nil, auth.ErrStorage
	}
	return data, nil
}

func (s *store) load() (State, error) {
	if !filepath.IsAbs(s.dir) {
		return State{}, auth.ErrStorage
	}
	data, err := s.read()
	if err != nil {
		return State{}, err
	}
	s.stamp = sha256.Sum256(data)
	if data == nil {
		return State{}, nil
	}
	var index State
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&index) != nil || dec.Decode(new(any)) != io.EOF || bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return State{}, auth.ErrStorage
	}
	seen := map[string]bool{}
	for i, item := range index.Accounts {
		p := item.Profile
		if !p.Valid() || seen[p.UUID] || minecraft.TextureURL(p.Skin.URL) != p.Skin.URL || minecraft.TextureURL(p.Cape.URL) != p.Cape.URL ||
			(p.Skin.Variant != "" && p.Skin.Variant != "SLIM" && p.Skin.Variant != "CLASSIC") || p.Cape.Variant != "" ||
			(item.License != auth.Owned && item.License != auth.Subscription && item.License != auth.Missing) {
			return State{}, auth.ErrStorage
		}
		seen[p.UUID] = true
		if !item.Avatar.Valid() {
			index.Accounts[i].Avatar = skin.Icon{}
		}
	}
	if index.Active != "" && !seen[index.Active] {
		return State{}, auth.ErrStorage
	}
	return index, nil
}

func (s *store) current() error {
	b, err := s.read()
	if err != nil {
		return err
	}
	if sha256.Sum256(b) != s.stamp {
		return auth.ErrConflict
	}
	return nil
}

// Write a complete record or keep the existing one. Refuse stale snapshots
// if another launcher changed the selection or signed an account out.
func (s *store) save(next State) error {
	data, err := json.Marshal(next)
	if err != nil || len(data) > maxIndex {
		return auth.ErrStorage
	}
	if err = s.current(); err != nil {
		return err
	}
	if sha256.Sum256(data) == s.stamp {
		return nil
	}
	if os.MkdirAll(s.dir, 0700) != nil {
		return auth.ErrStorage
	}
	f, err := os.CreateTemp(s.dir, ".accounts-*")
	if err != nil {
		return auth.ErrStorage
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if f.Close() != nil || err != nil {
		return auth.ErrStorage
	}
	if err = s.current(); err != nil {
		return err
	}
	if os.Rename(f.Name(), filepath.Join(s.dir, filename)) != nil {
		return auth.ErrStorage
	}
	s.stamp = sha256.Sum256(data)
	return nil
}
