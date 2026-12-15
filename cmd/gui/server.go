package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/javaruntime"
	"craftmind.local/nova/internal/launch"
)

//go:embed web/*
var web embed.FS

func send(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func reject(w http.ResponseWriter, code int, err error) {
	send(w, code, map[string]string{"error": userError(err)})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		reject(w, 400, errors.New("Проверьте параметры запроса."))
		return false
	}
	return true
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	for route, file := range map[string]string{"/{$}": "index.html", "/app.css": "app.css", "/app.js": "app.js"} {
		b, err := web.ReadFile("web/" + file)
		if err != nil {
			panic(err)
		}
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", map[string]string{"index.html": "text/html; charset=utf-8", "app.css": "text/css; charset=utf-8", "app.js": "text/javascript; charset=utf-8"}[file])
			w.Write(b)
		})
	}
	mux.HandleFunc("GET /settings", func(w http.ResponseWriter, r *http.Request) {
		send(w, 200, map[string]any{"Root": a.root, "Version": install.Version, "Memory": launch.Budget(), "Microsoft": "pending"})
	})
	mux.HandleFunc("POST /java", func(w http.ResponseWriter, r *http.Request) {
		if !decode(w, r, &struct{}{}) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		runtimes := javaruntime.Discover(ctx)
		if ctx.Err() != nil {
			reject(w, 408, ctx.Err())
			return
		}
		send(w, 200, map[string]any{"Runtimes": runtimes, "Memory": launch.Budget()})
	})
	mux.HandleFunc("GET /catalog", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		ids, err := install.Releases(ctx)
		if err != nil {
			reject(w, 502, err)
			return
		}
		send(w, 200, ids)
	})
	mux.HandleFunc("GET /loaders", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		q := r.URL.Query()
		ids, err := install.LoaderVersions(ctx, q.Get("mc"), q.Get("loader"))
		if err != nil {
			reject(w, 502, err)
			return
		}
		send(w, 200, ids)
	})
	mux.HandleFunc("POST /instances", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Root string }
		if !decode(w, r, &req) {
			return
		}
		all, err := install.Instances(req.Root)
		if err != nil {
			reject(w, 400, err)
			return
		}
		send(w, 200, all)
	})
	mux.HandleFunc("POST /install", func(w http.ResponseWriter, r *http.Request) {
		var req install.Request
		if !decode(w, r, &req) {
			return
		}
		if err := req.Validate(); err != nil {
			reject(w, 400, err)
			return
		}
		if err := a.start(req); err != nil {
			reject(w, 409, err)
			return
		}
		send(w, 202, a.snapshot())
	})
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) { send(w, 200, a.snapshot()) })
	for _, path := range []string{"/play", "/check"} {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			var req launch.Request
			if !decode(w, r, &req) {
				return
			}
			if err := req.Validate(); err != nil {
				reject(w, 400, err)
				return
			}
			i, err := install.Installed(req.Root, req.Name)
			if err != nil {
				reject(w, 400, err)
				return
			}
			if err := a.play(req, i, path == "/check"); err != nil {
				reject(w, 409, err)
				return
			}
			send(w, 202, a.snapshot())
		})
	}
	for _, path := range []string{"/stop", "/cancel"} {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			if !decode(w, r, &struct{}{}) {
				return
			}
			if err := a.cancelJob(path == "/stop"); err != nil {
				reject(w, 409, err)
				return
			}
			send(w, 202, a.snapshot())
		})
	}
	mux.HandleFunc("POST /quit", func(w http.ResponseWriter, r *http.Request) {
		if err := a.exit(); err != nil {
			reject(w, 409, err)
			return
		}
		send(w, 200, true)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'")
		// Reject foreign Host values (including DNS rebinding), cross-site
		// requests and ordinary HTML form submissions to the local installer.
		origin, site := r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site")
		if r.Host != a.host || (origin != "" && origin != "http://"+a.host) ||
			(site != "" && site != "none" && site != "same-origin") {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost {
			t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || t != "application/json" || r.Header.Get("X-Nova-Request") != "1" {
				http.Error(w, "Expected a local JSON request", http.StatusForbidden)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
