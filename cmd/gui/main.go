package main

import (
	"context"
	"embed"
	"io"
	"io/fs"
	"os"

	"craftmind.local/nova/internal/accounts"
	"craftmind.local/nova/internal/auth/microsoft"
	"craftmind.local/nova/internal/launcher"
	"craftmind.local/nova/internal/vault"
	"github.com/pkg/browser"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed frontend
var resources embed.FS

func desktop(app *App) *options.App {
	assets, err := fs.Sub(resources, "frontend")
	if err != nil {
		panic(err)
	}
	messages := windows.DefaultMessages()
	messages.ContactAdmin = "Для CRAFTMIND nova требуется Microsoft Edge WebView2 Runtime. Установите или обновите среду WebView2 и повторите запуск."
	messages.Error = "CRAFTMIND nova"
	messages.Webview2NotInstalled = "Отсутствует актуальная версия Microsoft Edge WebView2 Runtime."
	messages.WebView2ProcessCrash = "Процесс WebView2 завершился с ошибкой. Перезапустите CRAFTMIND nova."
	return &options.App{
		Title: "CRAFTMIND nova", Width: 1180, Height: 840, MinWidth: 560, MinHeight: 540,
		BackgroundColour: options.NewRGB(14, 20, 29),
		AssetServer:      &assetserver.Options{Assets: assets},
		Windows:          &windows.Options{Theme: windows.Dark, Messages: messages, WindowClassName: "CraftMindNova"},
		DragAndDrop:      &options.DragAndDrop{DisableWebViewDrop: true},
		Bind:             []any{app}, ErrorFormatter: launcher.FormatError,
		OnStartup:     app.startup,
		OnBeforeClose: func(context.Context) bool { app.close(); return false },
		OnShutdown:    func(context.Context) { app.close() },
	}
}

func run() error {
	root, err := launcher.DataFolder()
	if err != nil {
		return err
	}
	app := &App{}
	// No command output or OAuth URLs should be echoed by a desktop opener.
	browser.Stdout, browser.Stderr = io.Discard, io.Discard
	dir, storageErr := accounts.Directory()
	var manager *accounts.Manager
	if storageErr == nil {
		manager, storageErr = accounts.Open(dir, vault.System(), microsoft.Client{Open: browser.OpenURL, Returned: app.returnFromBrowser})
	}
	app.service = launcher.NewWithAccounts(root, manager, storageErr)
	// Keep the optional provider credential out of child processes.
	const key = "CRAFTMIND_CURSEFORGE_API_KEY"
	if value := os.Getenv(key); value != "" {
		if err := os.Unsetenv(key); err != nil {
			return err
		}
		app.service.ConfigureCurseForge(value)
	}
	err = wails.Run(desktop(app))
	app.close()
	app.service.Wait()
	return err
}

func main() {
	if err := run(); err != nil {
		alert("Не удалось открыть CRAFTMIND nova. " + err.Error())
		os.Exit(1)
	}
}
