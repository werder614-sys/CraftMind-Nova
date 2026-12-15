package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/launch"
	"craftmind.local/nova/internal/logsafe"
)

type status struct {
	Busy, Canceling, LoaderConfirmed bool
	Action, Result, Error            string
	Request                          install.Request
	Overall                          install.Progress
	Game                             *launch.Info
	Outcome                          *launch.Outcome
	PID                              int
	Log                              []string
}

type app struct {
	ctx        context.Context
	host, root string
	quit       chan struct{}
	jobs       sync.WaitGroup
	run        func(context.Context, install.Request, func(install.Progress)) error
	game       func(context.Context, launch.Request, bool) error

	mu      sync.Mutex
	state   status
	cancel  context.CancelFunc
	closing bool
}

func newApp(ctx context.Context, host, root string) *app {
	a := &app{ctx: ctx, host: host, root: root, quit: make(chan struct{}), run: install.Install}
	a.game = a.launch
	return a
}

func (a *app) snapshot() status {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.state
	s.Log = append([]string(nil), s.Log...)
	return s
}

// The disk log is more complete. Keep browser snapshots small even when a
// mod produces a sustained stream of output.
func (s *status) appendLog(line string) {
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

func (a *app) start(r install.Request) error {
	return a.begin("install", r, func(ctx context.Context) error { return a.run(ctx, r, a.progress) })
}

func (a *app) play(r launch.Request, i install.Instance, check bool) error {
	action := "play"
	if check {
		action = "check"
	}
	instance := install.Request{Root: r.Root, Name: i.Name, MC: i.MC, Loader: i.Loader, Version: i.Version, Mods: i.Mods}
	return a.begin(action, instance, func(ctx context.Context) error { return a.game(ctx, r, check) })
}

func (a *app) begin(action string, r install.Request, work func(context.Context) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing || a.state.Busy {
		return errors.New("Дождитесь окончания операции или закройте игру.")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cancel = cancel
	r.JavaPath = ""
	a.state = status{Busy: true, Action: action, Request: r}
	a.state.appendLog(fmt.Sprintf("%s · Minecraft %s · %s %s", r.Name, r.MC, r.Loader, r.Version))
	a.jobs.Go(func() {
		defer cancel()
		err := work(ctx)
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cancel = nil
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

func (a *app) launch(ctx context.Context, r launch.Request, check bool) error {
	c, err := launch.Prepare(ctx, r, a.progress)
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
	a.mu.Unlock()
	if check {
		return ctx.Err()
	}
	a.progress(install.Progress{Phase: "starting"})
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

func (a *app) event(e launch.Event) {
	a.mu.Lock()
	defer a.mu.Unlock()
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

func (a *app) progress(p install.Progress) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p.Phase != a.state.Overall.Phase {
		var line string
		switch p.Phase {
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
		case "starting":
			line = "Запускаем Minecraft в деморежиме."
		}
		if line != "" {
			a.state.appendLog(line)
		}
	}
	a.state.Overall = p
}

func (a *app) cancelJob(stop bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel == nil || a.state.Canceling {
		return errors.New("Нет активной операции.")
	}
	if stop != (a.state.PID != 0) {
		return errors.New("Состояние игры изменилось. Обновите страницу.")
	}
	a.state.Canceling = true
	a.cancel()
	return nil
}

func (a *app) exit() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state.Busy {
		return errors.New("Сначала закройте игру или отмените текущую операцию.")
	}
	if !a.closing {
		a.closing = true
		close(a.quit)
	}
	return nil
}

// Network and filesystem errors can reveal URLs, credentials or user paths.
func userError(err error) string {
	var network *url.Error
	var file *os.PathError
	msg := err.Error()
	switch {
	case errors.Is(err, auth.ErrNickname):
		return "Введите ник из 3–16 латинских букв, цифр или знаков подчёркивания."
	case errors.Is(err, auth.ErrApprovalPending):
		return "Вход Microsoft пока недоступен. Заявка на доступ к Minecraft Services рассматривается."
	case errors.Is(err, context.DeadlineExceeded):
		return "Истекло время ожидания. Проверьте подключение и повторите попытку."
	case errors.As(err, &network):
		return "Не удалось связаться с сервером загрузки. Проверьте интернет и повторите попытку."
	case strings.Contains(msg, "PKIX") || strings.Contains(msg, "SSLHandshake"):
		return "Java не доверяет сертификату сервера. Проверьте сеть или выберите Java с системными сертификатами."
	case strings.Contains(msg, "Java heap"):
		return "Недостаточно свободной памяти. Уменьшите лимит в настройках запуска или закройте другие программы."
	case strings.Contains(msg, "required Java"):
		return "Версия или архитектура Java не подходит. Очистите путь для автоматического выбора. " + msg
	case strings.Contains(msg, "Java") && !strings.Contains(msg, "Java Edition"):
		return "Не удалось использовать Java. Проверьте путь и версию или выберите автоматическую установку."
	case strings.Contains(msg, "existing mod") || strings.Contains(msg, "cannot safely replace"):
		return "В папке mods найден изменённый файл. Сохраните его отдельно и повторите проверку сборки."
	case strings.Contains(msg, "existing instance") || strings.Contains(msg, "instance exists"):
		return "Сборка с таким именем уже существует. Выберите её в списке или укажите другое имя."
	case strings.Contains(msg, "installer:"):
		return "Установщик загрузчика не создал проверенный клиент. Проверьте сеть и повторите установку. " + msg
	case strings.Contains(msg, "integrity failure") || strings.Contains(msg, "unexpected size"):
		return "Файл не прошёл проверку целостности. Повторите загрузку."
	case strings.Contains(msg, "Minecraft: exit") || strings.Contains(msg, "crash report"):
		return "Игра завершилась с ошибкой. Проверьте совместимость модов и откройте журнал."
	case errors.As(err, &file):
		return "Не удалось прочитать или сохранить файл. Проверьте папку, права на запись и свободное место."
	default:
		return logsafe.New().Line(msg)
	}
}
