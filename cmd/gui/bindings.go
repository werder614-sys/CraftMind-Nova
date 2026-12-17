package main

import (
	"context"
	"errors"
	"sync"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/launch"
	"craftmind.local/nova/internal/launcher"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const statusEvent = "nova:status"
const accountsEvent = "nova:accounts"

// Only the exported methods on App are exposed to the WebView. Lifecycle
// hooks and the process supervisor stay private to Go.
type App struct {
	service *launcher.Service
	mu      sync.Mutex
	window  context.Context
	closed  bool
}

func (a *App) startup(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.window != nil {
		return
	}
	a.window = ctx
	go a.service.WatchAccounts(func(snapshot launcher.AccountStatus) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if !a.closed {
			runtime.EventsEmit(ctx, accountsEvent, snapshot)
		}
	})
	a.service.Restore()
	go a.service.Watch(func(snapshot launcher.Status) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if !a.closed {
			runtime.EventsEmit(ctx, statusEvent, snapshot)
		}
	})
}

func (a *App) returnFromBrowser() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.window == nil {
		return
	}
	if runtime.WindowIsMinimised(a.window) {
		runtime.WindowUnminimise(a.window)
	}
	runtime.WindowShow(a.window)
}

func (a *App) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	a.window = nil
	a.service.Close()
}

type InitialState struct {
	Settings launcher.Settings
	Status   launcher.Status
	Accounts launcher.AccountStatus
}

// Subscribe before Initial to cover events racing with the initial snapshot.
func (a *App) Initial() InitialState {
	return InitialState{Settings: a.service.Settings(), Status: a.service.Status(), Accounts: a.service.Accounts()}
}

// Only opaque local profile IDs cross the account command boundary.
func (a *App) account(action, id string) (launcher.AccountStatus, error) {
	err := a.service.AccountAction(action, id)
	return a.service.Accounts(), err
}
func (a *App) SignIn(id string) (launcher.AccountStatus, error) { return a.account("login", id) }
func (a *App) SelectAccount(id string) (launcher.AccountStatus, error) {
	return a.account("select", id)
}
func (a *App) RefreshAccount(id string) (launcher.AccountStatus, error) {
	return a.account("refresh", id)
}
func (a *App) SignOut(id string) (launcher.AccountStatus, error) { return a.account("logout", id) }
func (a *App) RemoveAccount(id string) (launcher.AccountStatus, error) {
	return a.account("remove", id)
}
func (a *App) CancelAccount(id uint64) (launcher.AccountStatus, error) {
	err := a.service.CancelAccount(id)
	return a.service.Accounts(), err
}

func (a *App) Catalog() ([]string, error)                        { return a.service.Catalog() }
func (a *App) Loaders(mc, loader string) ([]string, error)       { return a.service.Loaders(mc, loader) }
func (a *App) Instances(root string) ([]install.Instance, error) { return a.service.Instances(root) }
func (a *App) DiscoverJava() (launcher.JavaOptions, error)       { return a.service.DiscoverJava() }

func (a *App) Install(request install.Request) (launcher.Status, error) {
	err := a.service.Install(request)
	return a.service.Status(), err
}
func (a *App) Check(request launch.Request) (launcher.Status, error) {
	err := a.service.Launch(request, true)
	return a.service.Status(), err
}
func (a *App) Play(request launch.Request) (launcher.Status, error) {
	err := a.service.Launch(request, false)
	return a.service.Status(), err
}

func (a *App) Cancel(id uint64) (launcher.Status, error) {
	err := a.service.Interrupt(id, 0)
	return a.service.Status(), err
}

func (a *App) Stop(id uint64, pid int) (launcher.Status, error) {
	a.mu.Lock()
	ctx := a.window
	a.mu.Unlock()
	s := a.service.Status()
	if ctx == nil || pid <= 0 || s.ID != id || s.PID != pid || s.Canceling {
		return s, errors.New("Нет активной игры для остановки.")
	}
	answer, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type: runtime.QuestionDialog, Title: "Остановить Minecraft?",
		Message:       "Сначала сохраните мир. Если игра не ответит за 15 секунд, процесс завершится принудительно. Остановить игру?",
		DefaultButton: "No", CancelButton: "No",
	})
	if err == nil && answer == "Yes" {
		err = a.service.Interrupt(id, pid)
	}
	return a.service.Status(), err
}
