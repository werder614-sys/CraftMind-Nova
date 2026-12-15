package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"
)

func dataFolder() (string, error) {
	if runtime.GOOS == "windows" {
		const old = `C:\Craftmind\NovaData`
		if info, err := os.Stat(old); err == nil && info.IsDir() {
			return old, nil
		}
		if local := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
			return filepath.Join(local, "Craftmind", "NovaData"), nil
		}
	}
	dir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Craftmind", "NovaData"), nil
}

func run(autoOpen bool) error {
	root, err := dataFolder()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	host := ln.Addr().String()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a := newApp(ctx, host, root)
	srv := &http.Server{
		Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	errs := make(chan error, 1)
	go func() { errs <- srv.Serve(ln) }()
	addr := "http://" + host + "/"
	fmt.Println("CRAFTMIND nova", addr)
	if autoOpen {
		go func() {
			if err := openBrowser(addr); err != nil {
				alert("Откройте в браузере адрес " + addr)
			}
		}()
	}
	select {
	case <-a.quit:
	case <-ctx.Done():
	case err = <-errs:
	}
	stop()
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
	a.jobs.Wait()
	return err
}

func main() {
	noBrowser := flag.Bool("no-browser", false, "print the local address without opening the system browser")
	flag.Parse()
	if err := run(!*noBrowser); err != nil {
		alert("Не удалось открыть CRAFTMIND nova. " + err.Error())
		os.Exit(1)
	}
}
