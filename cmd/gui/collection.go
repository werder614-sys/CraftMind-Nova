package main

import (
	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
	"craftmind.local/nova/internal/launcher"
	"fmt"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"os/exec"
	"runtime"
)

func (a *App) Target(root, name string) (collection.Target, error) {
	return install.ProjectTarget(root, name, nil)
}
func (a *App) analysisProgress(phase string, n, total int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.closed && a.window != nil {
		if total > 0 {
			phase = fmt.Sprintf("%s · %d/%d", phase, n, total)
		}
		wr.EventsEmit(a.window, "nova:analysis", phase)
	}
}
func (a *App) Analyze(root, name string, t collection.Target, edit string, items []content.Item) (launcher.Suggestions, error) {
	return a.service.Analyze(root, name, t, edit, items, a.analysisProgress)
}
func (a *App) Inspect(root, name string) (*install.Inventory, error) {
	return a.service.Inspect(root, name, a.analysisProgress)
}
func (a *App) Rename(root, name, label string) error {
	if a.service.Status().Busy {
		return content.ErrInvalid
	}
	return install.Rename(root, name, label)
}
func (a *App) OpenInstance(root, name string) error {
	folder, e := install.InstanceFolder(root, name)
	if e != nil {
		return e
	}
	program := "xdg-open"
	if runtime.GOOS == "windows" {
		program = "explorer.exe"
	} else if runtime.GOOS == "darwin" {
		program = "open"
	}
	cmd := exec.Command(program, folder)
	if e = cmd.Start(); e != nil {
		return e
	}
	go cmd.Wait()
	return nil
}
func (a *App) CancelAnalysis() { a.service.CancelAnalysis() }

func (a *App) Candidates(plan, id, text string, global bool) ([]collection.Candidate, error) {
	return a.service.Candidates(plan, id, text, global)
}

func (a *App) InstallCollection(id, name, java string, target, external bool) (launcher.Status, error) {
	err := a.service.InstallCollection(id, name, java, target, external)
	return a.service.Status(), err
}
