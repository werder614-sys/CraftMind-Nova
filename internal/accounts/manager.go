package accounts

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/auth/microsoft"
	"craftmind.local/nova/internal/auth/minecraft"
	"craftmind.local/nova/internal/auth/xbox"
	"craftmind.local/nova/internal/skin"
)

type Snapshot struct {
	Active   string
	Accounts []Account
	Verified bool
}

type Manager struct {
	mu    sync.Mutex
	disk  store
	state State
	ms    microsoft.Client
	xbox  xbox.Client
	mc    minecraft.Client
	skins skin.Renderer
	vault auth.CredentialVault
	// Only the active account has an in-memory Minecraft access token.
	session minecraft.Session
}

func Open(dir string, vault auth.CredentialVault, ms microsoft.Client) (*Manager, error) {
	if vault == nil {
		return nil, auth.ErrVault
	}
	m := &Manager{disk: store{dir: dir}, vault: vault, ms: ms, xbox: xbox.Client{HTTP: ms.HTTP}, mc: minecraft.Client{HTTP: ms.HTTP}, skins: skin.Renderer{Transport: ms.HTTP.Transport}}
	var err error
	m.state, err = m.disk.load()
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return Snapshot{Active: m.state.Active, Accounts: slices.Clone(m.state.Accounts), Verified: m.session.Usable(time.Now())}
}

type Progress func(stage string)

func (p Progress) stage(s string) {
	if p != nil {
		p(s)
	}
}

func (m *Manager) persist(next State) error {
	if err := m.disk.save(next); err != nil {
		m.session = minecraft.Session{}
		return err
	}
	m.state = next
	return nil
}

func (m *Manager) begin(ctx context.Context) (func(), error) {
	done, err := m.disk.begin(ctx)
	if err != nil {
		m.session = minecraft.Session{}
	}
	return done, err
}

func (m *Manager) Select(ctx context.Context, id string, notify Progress) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	idx := m.state.find(id)
	if id != "" && idx < 0 {
		return auth.ErrAccountMismatch
	}
	done, err := m.begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	next := m.state.clone()
	next.Active = id
	if err := m.persist(next); err != nil {
		return err
	}
	m.session = minecraft.Session{}
	if id == "" || !m.state.Accounts[idx].SignedIn {
		return nil
	}
	_, err = m.verify(ctx, id, false, notify)
	return err
}

// SignIn adds a profile, or reauthenticates exactly the requested UUID.
// A failed attempt cannot replace the previous account or its credential.
func (m *Manager) SignIn(ctx context.Context, expected string, notify Progress) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if expected != "" && (expected != m.state.Active || m.state.find(expected) < 0) {
		return auth.ErrAccountMismatch
	}
	if err := m.disk.current(); err != nil {
		m.session = minecraft.Session{}
		return err
	}
	notify.stage("browser")
	grant, err := m.ms.Authorize(ctx)
	if err != nil {
		return err
	}
	session, err := m.exchange(ctx, grant.Access, notify)
	if err != nil {
		return err
	}
	account, err := m.profile(ctx, session, expected, true, notify)
	if err != nil {
		return err
	}
	id := account.Profile.UUID
	// Never hold a cross-process lock while waiting for browser consent.
	done, err := m.begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	notify.stage("saving")
	if err = m.vault.Save(ctx, id, grant.Refresh); err != nil {
		return err
	}
	if err = m.accept(account, session); err != nil {
		// Do not leave a new, orphaned refresh token after a failed write.
		i := m.state.find(id)
		if i < 0 || !m.state.Accounts[i].SignedIn {
			if cleanup := m.vault.Delete(context.WithoutCancel(ctx), id); cleanup != nil {
				return cleanup
			}
		}
		return err
	}
	return nil
}

func (m *Manager) exchange(ctx context.Context, msa auth.Secret, notify Progress) (minecraft.Session, error) {
	notify.stage("xbox")
	ticket, err := m.xbox.Authenticate(ctx, msa)
	if err != nil {
		return minecraft.Session{}, err
	}
	notify.stage("minecraft")
	return m.mc.Login(ctx, ticket)
}

func (m *Manager) profile(ctx context.Context, s minecraft.Session, expected string, force bool, notify Progress) (Account, error) {
	notify.stage("license")
	license, err := m.mc.License(ctx, s)
	if err != nil {
		return Account{}, err
	}
	notify.stage("profile")
	p, err := m.mc.Profile(ctx, s)
	if err != nil {
		return Account{}, err
	}
	if expected != "" && expected != p.UUID {
		return Account{}, auth.ErrAccountMismatch
	}
	notify.stage("skin")
	var previous skin.Icon
	if i := m.state.find(p.UUID); i >= 0 && m.state.Accounts[i].Profile.Skin == p.Skin {
		previous = m.state.Accounts[i].Avatar
	}
	avatar := m.skins.Resolve(ctx, p.Skin, previous, force)
	if err := ctx.Err(); err != nil {
		return Account{}, err
	}
	return Account{Profile: p, License: license, Avatar: avatar, SignedIn: true}, nil
}

func (m *Manager) accept(account Account, s minecraft.Session) error {
	next := m.state.clone()
	next.Active = account.Profile.UUID
	if i := next.find(next.Active); i >= 0 {
		next.Accounts[i] = account
	} else {
		next.Accounts = append(next.Accounts, account)
	}
	if err := m.persist(next); err != nil {
		return err
	}
	m.session = s
	return nil
}

func (m *Manager) renew(ctx context.Context, id string, notify Progress) (minecraft.Session, error) {
	notify.stage("renew")
	old, err := m.vault.Load(ctx, id)
	if err != nil {
		return minecraft.Session{}, err
	}
	grant, err := m.ms.Refresh(ctx, old)
	if err != nil {
		return minecraft.Session{}, err
	}
	if grant.Refresh != old {
		if err := m.disk.current(); err != nil {
			return minecraft.Session{}, err
		}
		// A replacement may invalidate its predecessor even when a later
		// service is down. Keep the new credential before continuing.
		if err := m.vault.Save(ctx, id, grant.Refresh); err != nil {
			return minecraft.Session{}, err
		}
	}
	return m.exchange(ctx, grant.Access, notify)
}

func (m *Manager) Refresh(ctx context.Context, id string, notify Progress) error {
	_, err := m.verifySelected(ctx, id, true, notify)
	return err
}

// Identity rechecks ownership and the live Java profile on every launch.
// A saved account, a screenshot, or stale cached data cannot enable play.
func (m *Manager) Identity(ctx context.Context, id string) (auth.Identity, error) {
	return m.verifySelected(ctx, id, false, nil)
}

func (m *Manager) verifySelected(ctx context.Context, id string, force bool, notify Progress) (auth.Identity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	done, err := m.begin(ctx)
	if err != nil {
		return auth.Identity{}, err
	}
	defer done()
	return m.verify(ctx, id, force, notify)
}

func (m *Manager) verify(ctx context.Context, id string, force bool, notify Progress) (auth.Identity, error) {
	if id == "" || id != m.state.Active {
		return auth.Identity{}, auth.ErrAccountMismatch
	}
	idx := m.state.find(id)
	if idx < 0 || !m.state.Accounts[idx].SignedIn {
		return auth.Identity{}, auth.ErrSession
	}
	if err := m.disk.current(); err != nil {
		return auth.Identity{}, err
	}
	s := m.session
	var entry Account
	var err error
	if force || !s.Usable(time.Now()) {
		s, err = m.renew(ctx, id, notify)
	}
	if err == nil {
		entry, err = m.profile(ctx, s, id, force, notify)
	}
	if errors.Is(err, auth.ErrRejectedToken) {
		// Expiration can precede expires_in. Renew once, never loop.
		s, err = m.renew(ctx, id, notify)
		if err == nil {
			entry, err = m.profile(ctx, s, id, force, notify)
		}
		if errors.Is(err, auth.ErrRejectedToken) {
			err = auth.ErrSession
		}
	}
	if err != nil {
		m.session = minecraft.Session{}
		switch err {
		case auth.ErrSession:
			if e := m.forget(ctx, id, false); e != nil {
				return auth.Identity{}, e
			}
		case auth.ErrLicense:
			next := m.state.clone()
			next.Accounts[idx].License = auth.Missing
			if e := m.persist(next); e != nil {
				return auth.Identity{}, e
			}
		}
		return auth.Identity{}, err
	}
	if err = m.accept(entry, s); err != nil {
		return auth.Identity{}, err
	}
	return auth.Online(entry.Profile, entry.License, s.XUID, s.Access)
}

// SignOut keeps a display-only profile. Remove also erases its local icon
// and metadata. Neither operation affects the Microsoft account or worlds.
func (m *Manager) SignOut(ctx context.Context, id string, remove bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	done, err := m.begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	return m.forget(ctx, id, remove)
}
func (m *Manager) forget(ctx context.Context, id string, remove bool) error {
	idx := m.state.find(id)
	if idx < 0 || id == "" || m.state.Active != id {
		return auth.ErrAccountMismatch
	}
	if err := m.disk.current(); err != nil {
		return err
	}
	m.session = minecraft.Session{}
	if err := m.vault.Delete(ctx, id); err != nil {
		return err
	}
	next := m.state.clone()
	if remove {
		next.Accounts = slices.Delete(next.Accounts, idx, idx+1)
		next.Active = ""
	} else {
		next.Accounts[idx].SignedIn = false
	}
	return m.persist(next)
}
