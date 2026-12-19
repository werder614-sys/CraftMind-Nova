// Package launcher coordinates the installer and the game independently of
// the desktop toolkit. The window owns preparation, never a running JVM.
package launcher

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/launch"
	"craftmind.local/nova/internal/logsafe"
)

type Status struct {
	ID, Revision                     uint64
	Busy, Canceling, LoaderConfirmed bool
	Action, Result, Error            string
	Request                          install.Request
	Overall                          install.Progress
	Game                             *launch.Info
	Outcome                          *launch.Outcome
	PID                              int
	Log                              []string
}

type Service struct {
	plans          map[string]snapshot
	retrySession   collection.Session
	retryScope     [3]string
	inventory      *install.Inventory
	cancelAnalysis context.CancelFunc
	ctx            context.Context
	closeWindow    context.CancelFunc
	root           string
	curseForgeKey  string
	updates        chan struct{}
	jobs           sync.WaitGroup
	run            func(context.Context, install.Request, func(install.Progress)) error
	game           func(context.Context, launch.Request, bool) error

	mu                 sync.Mutex
	state              Status
	accounts           accountService
	cancel             context.CancelFunc
	closing, handedOff bool
}

func New(root string) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	a := &Service{ctx: ctx, closeWindow: cancel, root: root, updates: make(chan struct{}, 1), run: install.Install}
	a.accounts.update = make(chan struct{}, 1)
	a.game = a.launch
	return a
}

func (a *Service) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.state
	s.Log = append([]string(nil), s.Log...)
	return s
}

// changed runs under mu. A pending notification always represents the latest
// snapshot, even if a download or a noisy mod advances it thousands of times.
func (a *Service) changed() {
	a.state.Revision++
	select {
	case a.updates <- struct{}{}:
	default:
	}
}

// Watch sends a bounded stream of complete snapshots and never polls at idle.
// A final update stays pending while a previous emission is being throttled.
func (a *Service) Watch(emit func(Status)) {
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-a.updates:
		}
		s := a.Status()
		if a.ctx.Err() != nil {
			return
		}
		emit(s)
		if s.Busy {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(80 * time.Millisecond):
			}
		}
	}
}

// The disk log is more complete. Keep UI snapshots small even when a
// mod produces a sustained stream of output.
func (s *Status) appendLog(line string) {
	if len(line) > 2048 {
		runes := []rune(line)
		if len(runes) > 2048 {
			line = string(runes[:2048]) + "…"
		}
	}
	if len(s.Log) >= 200 {
		s.Log = s.Log[1:]
	}
	s.Log = append(s.Log, line)
}

func (a *Service) Install(r install.Request) error {
	if err := r.Validate(); err != nil {
		return err
	}
	return a.begin("install", r, "", func(ctx context.Context) error { return a.run(ctx, r, a.progress) })
}

func (a *Service) Launch(r launch.Request, check bool) error {
	if err := r.Validate(); err != nil {
		return err
	}
	i, err := install.Installed(r.Root, r.Name)
	if err != nil {
		return err
	}
	action := "play"
	if check {
		action = "check"
	}
	instance := install.Request{Root: r.Root, Name: i.Name, MC: i.MC, Loader: i.Loader, Version: i.Version, Mods: i.Mods}
	return a.begin(action, instance, r.AccountID, func(ctx context.Context) error { return a.game(ctx, r, check) })
}

func (a *Service) begin(action string, r install.Request, accountID string, work func(context.Context) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing || a.state.Busy || a.accounts.status.Busy || a.cancelAnalysis != nil {
		return errors.New("Дождитесь окончания операции или закройте игру.")
	}
	if action != "install" && accountID != a.accounts.status.View.Active {
		return auth.ErrAccountMismatch
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	r.JavaPath = ""
	a.state = Status{ID: a.state.ID + 1, Revision: a.state.Revision, Busy: true, Action: action, Request: r}
	a.state.appendLog(fmt.Sprintf("%s · Minecraft %s · %s %s", r.Name, r.MC, r.Loader, r.Version))
	a.changed()
	a.jobs.Go(func() {
		defer cancel()
		err := work(ctx)
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cancel = nil
		a.handedOff = false
		defer a.changed()
		s := &a.state
		s.Busy, s.Canceling, s.PID = false, false, 0
		switch {
		case errors.Is(err, context.Canceled):
			if s.Outcome != nil && s.Outcome.Started {
				s.Result = "stopped"
				s.appendLog("Игра остановлена.")
			} else {
				s.Result = "canceled"
				s.appendLog("Операция отменена. Проверенные файлы остались в кэше.")
			}
		case err != nil:
			s.Result = "error"
			s.Error = logsafe.New(r.Root).Line(userError(err))
			s.appendLog(s.Error)
		case action == "install":
			s.Result = "installed"
			s.appendLog("Файлы установлены. Выберите «Играть» рядом со сборкой.")
		case action == "check":
			s.Result = "ready"
			s.appendLog("Файлы проверены. Команда запуска готова.")
		default:
			s.Result = "exited"
			s.appendLog("Процесс игры завершён.")
		}
	})
	return nil
}

func (a *Service) launch(ctx context.Context, r launch.Request, check bool) error {
	c, err := launch.PrepareWithAccount(ctx, r, a.progress, a.accountProvider(r.AccountID))
	if err != nil {
		return err
	}
	defer c.Close()
	a.mu.Lock()
	info := c.Info
	a.state.Game = &info
	a.state.appendLog(fmt.Sprintf("Java %s · %s · %d МиБ", info.Java, info.Arch, info.MemoryMiB))
	a.state.appendLog(fmt.Sprintf("Classpath · %d файлов. Нативные библиотеки · %d.", info.ClasspathEntries, info.Natives))
	a.state.appendLog("Точка входа · " + info.MainClass)
	a.changed()
	a.mu.Unlock()
	if check {
		return ctx.Err()
	}
	if err := a.starting(ctx); err != nil {
		return err
	}
	result, err := c.Run(ctx, a.event)
	a.mu.Lock()
	a.state.Outcome = &result
	if result.Log != "" {
		a.state.appendLog("Журнал · " + result.Log)
	}
	if result.CrashReport != "" {
		a.state.appendLog("Отчёт о сбое · " + result.CrashReport)
	}
	a.mu.Unlock()
	return err
}

func (a *Service) event(e launch.Event) {
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.changed()
	if e.PID != 0 {
		a.state.PID = e.PID
		a.state.Overall = install.Progress{Phase: "running"}
	}
	if e.LoaderConfirmed {
		a.state.LoaderConfirmed = true
	}
	if e.Line != "" {
		a.state.appendLog(e.Line)
	}
}

func (a *Service) progress(p install.Progress) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p.Phase != a.state.Overall.Phase {
		var line string
		switch p.Phase {
		case "account":
			line = "Проверяем сессию, лицензию и профиль Minecraft."
		case "preparing":
			line = "Читаем профили игры и загрузчика."
		case "checking", "java-checking":
			line = fmt.Sprintf("Проверяем файлы в кэше · %d.", p.Count)
		case "downloading", "java-downloading":
			line = fmt.Sprintf("Из кэша · %d. Осталось загрузить · %d.", p.Cached, p.Count-p.Cached)
		case "installing":
			line = "Завершаем проверку файлов."
		case "processing":
			line = "Работает официальный установщик загрузчика. Это может занять несколько минут."
		case "java":
			line = "Проверяем версию и архитектуру Java."
		case "java-preparing":
			line = "Подбираем Java из каталога Mojang."
		case "natives":
			line = "Подготавливаем нативные библиотеки."
		}
		if line != "" {
			a.state.appendLog(line)
		}
	}
	if p.Retry > 0 {
		a.state.appendLog(fmt.Sprintf("Сбой сети. Попытка %d через %.1f с · %s", p.Retry, float64(p.WaitMS)/1000, p.Path))
	}
	if p.Resumed > 0 {
		a.state.appendLog(fmt.Sprintf("Докачка с байта %d · %s", p.Resumed, p.Path))
	}
	a.state.Overall = p
	a.changed()
}

// Serialize the hand-off to Client.Run with window close. Once handed off,
// only the explicit Stop action may cancel this context, even before the
// child has reported its PID. Client.Close must run after the JVM exits.
func (a *Service) starting(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing || ctx.Err() != nil {
		return context.Canceled
	}
	a.handedOff = true
	a.state.Overall = install.Progress{Phase: "starting"}
	if a.state.Game != nil && a.state.Game.Online {
		a.state.appendLog("Запускаем Minecraft с аккаунтом Microsoft.")
	} else {
		a.state.appendLog("Запускаем Minecraft в деморежиме.")
	}
	a.changed()
	return nil
}

// Interrupt refuses a stale confirmation and never turns a preparation
// cancellation into a request to stop a game that started meanwhile.
func (a *Service) Interrupt(id uint64, pid int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing || a.cancel == nil || a.state.Canceling {
		return errors.New("Нет активной операции.")
	}
	if a.state.ID != id || a.state.PID != pid || a.handedOff != (pid > 0) {
		return errors.New("Состояние изменилось. Проверьте текущую операцию.")
	}
	a.state.Canceling = true
	a.changed()
	a.cancel()
	return nil
}

// Close is idempotent and does not wait on the native UI thread.
func (a *Service) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing {
		return
	}
	a.closing = true
	a.closeWindow()
	if a.cancel != nil && !a.handedOff {
		a.cancel()
	}
}

// Wait is called only after Close and after Wails has destroyed the window.
// Continue draining Java's pipes and writing the game log until normal exit.
func (a *Service) Wait() { a.jobs.Wait() }
