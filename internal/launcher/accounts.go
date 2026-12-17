package launcher

import (
	"context"
	"errors"
	"slices"
	"time"

	"craftmind.local/nova/internal/accounts"
	"craftmind.local/nova/internal/auth"
)

// AccountStatus is a public view, independent of the session and vault.
type AccountStatus struct {
	ID, Revision               uint64
	Busy, Available            bool
	Action, Stage, Code, Error string
	View                       accounts.Snapshot
}

type accountService struct {
	manager *accounts.Manager
	update  chan struct{}
	status  AccountStatus
	cancel  context.CancelFunc
}

func NewWithAccounts(root string, m *accounts.Manager, initErr error) *Service {
	s := New(root)
	s.accounts.manager = m
	if initErr != nil || m == nil {
		s.accounts.status.Error = userError(auth.ErrStorage)
		s.accounts.status.Code = string(auth.ErrStorage)
		return s
	}
	s.accounts.status.Available = true
	s.accounts.status.View = m.Snapshot()
	return s
}

func (s *Service) Accounts() AccountStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.accounts.status
	state.View.Accounts = slices.Clone(state.View.Accounts)
	return state
}

func (s *Service) accountChanged() {
	s.accounts.status.Revision++
	select {
	case s.accounts.update <- struct{}{}:
	default:
	}
}

func (s *Service) WatchAccounts(emit func(AccountStatus)) {
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.accounts.update:
			if s.ctx.Err() == nil {
				emit(s.Accounts())
			}
		}
	}
}

func (s *Service) Restore() {
	a := s.Accounts()
	for _, item := range a.View.Accounts {
		if item.Profile.UUID == a.View.Active && item.SignedIn {
			_ = s.AccountAction("restore", a.View.Active)
			return
		}
	}
}

// All state-changing account operations share the game operation gate. While
// an instance is preparing, its selected account cannot be changed underneath it.
func (s *Service) AccountAction(action, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := &s.accounts
	if s.closing || s.state.Busy || a.status.Busy {
		return errors.New("Дождитесь окончания операции или закройте игру.")
	}
	if !a.status.Available || a.manager == nil {
		return auth.ErrStorage
	}
	switch action {
	case "login":
		if id != "" && id != a.status.View.Active {
			return auth.ErrAccountMismatch
		}
	case "select":
	case "restore", "refresh", "logout", "remove":
		if id == "" || id != a.status.View.Active {
			return auth.ErrAccountMismatch
		}
	default:
		return auth.ErrSignIn
	}
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Minute)
	a.cancel = cancel
	a.status.ID++
	a.status.Action = action
	a.status.Stage = "starting"
	a.status.Code, a.status.Error = "", ""
	a.status.Busy = true
	s.accountChanged()
	notify := func(stage string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		a.status.Stage = stage
		s.accountChanged()
	}
	s.jobs.Go(func() {
		defer cancel()
		var err error
		switch action {
		case "login":
			err = a.manager.SignIn(ctx, id, notify)
		case "restore", "select":
			err = a.manager.Select(ctx, id, notify)
		case "refresh":
			err = a.manager.Refresh(ctx, id, notify)
		case "logout", "remove":
			err = a.manager.SignOut(ctx, id, action == "remove")
		}
		view := a.manager.Snapshot()
		s.mu.Lock()
		defer s.mu.Unlock()
		a.cancel = nil
		a.status.Busy = false
		a.status.Stage = ""
		s.accountResult(view, err)
	})
	return nil
}

func (s *Service) accountResult(view accounts.Snapshot, err error) {
	a := &s.accounts.status
	a.View = view
	a.Code, a.Error = "", ""
	if err != nil {
		var problem auth.Problem
		switch {
		case errors.Is(err, context.Canceled):
			problem = auth.ErrCanceled
		case errors.Is(err, context.DeadlineExceeded):
			problem = auth.ErrTimeout
		case !errors.As(err, &problem):
			problem = auth.ErrSignIn
		}
		a.Code = string(problem)
		a.Error = userError(problem)
	}
	s.accountChanged()
}

func (s *Service) CancelAccount(id uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := &s.accounts
	if s.closing || a.cancel == nil || a.status.ID != id || !a.status.Busy || a.status.Action == "logout" || a.status.Action == "remove" || a.status.Stage == "saving" {
		return errors.New("Состояние аккаунта изменилось.")
	}
	a.cancel()
	return nil
}

func (s *Service) accountProvider(id string) auth.Provider {
	if id == "" {
		return nil
	}
	return auth.ProviderFunc(func(ctx context.Context) (auth.Identity, error) {
		m := s.accounts.manager
		if m == nil {
			return auth.Identity{}, auth.ErrSession
		}
		user, err := m.Identity(ctx, id)
		view := m.Snapshot()
		s.mu.Lock()
		s.accounts.status.Action = "verify"
		s.accountResult(view, err)
		s.mu.Unlock()
		return user, err
	})
}
