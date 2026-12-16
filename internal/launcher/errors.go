package launcher

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"

	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/logsafe"
)

// FormatError is the single error boundary used by the desktop bindings.
func FormatError(err error) any {
	return userError(err)
}

// Network and filesystem errors can reveal URLs, credentials or user paths.
func userError(err error) string {
	var network *url.Error
	var file *os.PathError
	msg := err.Error()
	switch {
	case errors.Is(err, context.Canceled):
		return "Операция отменена."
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
	case msg == "invalid instance name":
		return "Проверьте название сборки."
	case msg == "invalid data folder or instance name" || strings.Contains(msg, "absolute local data folder"):
		return "Укажите полный путь к локальной папке данных и проверьте название сборки."
	case strings.Contains(msg, "finish installing"):
		return "Завершите установку сборки перед запуском."
	default:
		return logsafe.New().Line(msg)
	}
}
