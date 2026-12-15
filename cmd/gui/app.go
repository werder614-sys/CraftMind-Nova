package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"

	"craftmind.local/nova/install"
)

type status struct {
	Busy, Canceling bool
	Result          string
	Request         install.Request
	Overall         install.Progress
	Log             []string
}

type app struct {
	ctx        context.Context
	host, root string
	quit       chan struct{}
	jobs       sync.WaitGroup
	run        func(context.Context, install.Request, func(install.Progress)) error

	mu      sync.Mutex
	state   status
	cancel  context.CancelFunc
	closing bool
}

func newApp(ctx context.Context, host, root string) *app {
	return &app{ctx: ctx, host: host, root: root, quit: make(chan struct{}), run: install.Install}
}

func (a *app) snapshot() status {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.state
	s.Log = append([]string(nil), s.Log...)
	return s
}

func (a *app) start(r install.Request) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing || a.state.Busy {
		return errors.New("Дождитесь окончания установки или отмените её.")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cancel = cancel
	a.state = status{Busy: true, Request: r, Log: []string{fmt.Sprintf("%s · Minecraft %s · %s %s", r.Name, r.MC, r.Loader, r.Version)}}
	a.jobs.Go(func() {
		defer cancel()
		err := a.run(ctx, r, a.progress)
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cancel = nil
		a.state.Busy = false
		a.state.Canceling = false
		switch {
		case errors.Is(err, context.Canceled):
			a.state.Result = "canceled"
			a.state.Log = append(a.state.Log, "Установка отменена. Проверенные файлы остались в кэше.")
		case err != nil:
			a.state.Result = "error"
			a.state.Log = append(a.state.Log, userError(err))
		default:
			a.state.Result = "installed"
			a.state.Log = append(a.state.Log, "Файлы установлены. Запуск игры в этой версии недоступен.")
		}
	})
	return nil
}

func (a *app) progress(p install.Progress) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p.Phase != a.state.Overall.Phase {
		var line string
		switch p.Phase {
		case "preparing":
			line = "Получаем метаданные игры, загрузчика и выбранных модов."
		case "checking":
			line = fmt.Sprintf("Проверяем кэш. В очереди файлов: %d.", p.Count)
		case "downloading":
			line = fmt.Sprintf("Из кэша: %d. Осталось загрузить: %d.", p.Cached, p.Count-p.Cached)
		case "installing":
			line = "Сохраняем профиль сборки."
		}
		if line != "" {
			a.state.Log = append(a.state.Log, line)
		}
	}
	a.state.Overall = p
}

func (a *app) cancelInstall() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel == nil {
		return errors.New("Нет активной установки.")
	}
	a.state.Canceling = true
	a.cancel()
	return nil
}

func (a *app) exit() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state.Busy {
		return errors.New("Сначала завершите или отмените установку.")
	}
	if !a.closing {
		a.closing = true
		close(a.quit)
	}
	return nil
}

// Network errors can include query strings. Filesystem errors can include a
// home directory. Neither belongs in a log that a player might share.
func userError(err error) string {
	var network *url.Error
	var file *os.PathError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "Сервер не ответил вовремя. Проверьте подключение и повторите попытку."
	case errors.As(err, &network):
		return "Не удалось связаться с сервером загрузки. Проверьте интернет и повторите попытку."
	case errors.As(err, &file):
		return "Не удалось прочитать или сохранить файл. Проверьте папку, права на запись и свободное место."
	default:
		return err.Error()
	}
}
