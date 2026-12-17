package launcher

import "craftmind.local/nova/internal/auth"

func accountError(code auth.Problem) string {
	switch code {
	case auth.ErrCanceled:
		return "Вход или обновление аккаунта отменены."
	case auth.ErrTimeout:
		return "Время ожидания входа истекло. Повторите попытку."
	case auth.ErrBrowser:
		return "Не удалось открыть системный браузер. Проверьте браузер по умолчанию."
	case auth.ErrCallback:
		return "Не удалось принять ответ на localhost. Проверьте разрешения лаунчера и повторите вход."
	case auth.ErrRegistration:
		return "Сервис отклонил запрос приложения. Проверьте регистрацию приложения и разрешения Minecraft Services."
	case auth.ErrSession:
		return "Сессия истекла или доступ отозван. Войдите в Microsoft снова."
	case auth.ErrXboxProfile:
		return "У аккаунта нет профиля Xbox. Создайте его на xbox.com и повторите вход."
	case auth.ErrXboxRegion:
		return "Xbox недоступен в регионе аккаунта."
	case auth.ErrXboxChild:
		return "Семейные настройки Xbox ограничивают доступ. Проверьте разрешения с организатором семейной группы."
	case auth.ErrXboxAge:
		return "Xbox требует подтверждения возраста. Пройдите проверку на xbox.com."
	case auth.ErrXboxRestriction:
		return "Xbox ограничил доступ. Проверьте статус аккаунта и условия использования на xbox.com."
	case auth.ErrMicrosoftDown:
		return "Нет связи с Microsoft. Проверьте интернет и повторите попытку позже."
	case auth.ErrXboxDown:
		return "Нет связи с Xbox. Повторите попытку позже."
	case auth.ErrMinecraftDown:
		return "Minecraft Services временно недоступны. Проверьте подключение и повторите попытку."
	case auth.ErrLicense:
		return "Доступ к Minecraft: Java Edition не подтверждён. Проверьте лицензию или подписку и выбранный аккаунт."
	case auth.ErrProfile:
		return "Доступ к игре есть, но профиль Java Edition не создан. Создайте его на minecraft.net и повторите вход."
	case auth.ErrResponse:
		return "Сервис вернул неполные данные аккаунта. Повторите вход позже."
	case auth.ErrAccountMismatch:
		return "Выбран другой аккаунт. Проверьте профиль и повторите действие."
	case auth.ErrVault:
		return "Системное хранилище недоступно. Проверьте Диспетчер учётных данных Windows или разблокируйте Secret Service в Linux."
	case auth.ErrStorage:
		return "Не удалось прочитать или сохранить профили. Проверьте папку настроек Craftmind/Nova и права на запись."
	case auth.ErrConflict:
		return "Список аккаунтов изменился в другом окне. Перезапустите лаунчер."
	case auth.ErrAccountBusy:
		return "Другое окно работает с аккаунтами. Дождитесь завершения операции и повторите попытку."
	default:
		return "Не удалось войти в Microsoft. Повторите вход."
	}
}
