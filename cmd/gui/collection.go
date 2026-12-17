package main

import (
	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/launcher"
)

func (a *App) Target(root, name string) (collection.Target, error) {
	return install.ProjectTarget(root, name, nil)
}
func (a *App) Analyze(root, name string, t collection.Target) (launcher.Analysis, error) {
	return a.service.Analyze(root, name, t)
}
func (a *App) CancelAnalysis() { a.service.CancelAnalysis() }

func (a *App) Candidates(plan, id, text string) ([]collection.Candidate, error) {
	return a.service.Candidates(plan, id, text)
}

func (a *App) InstallCollection(id, name, java string) (launcher.Status, error) {
	err := a.service.InstallCollection(id, name, java)
	return a.service.Status(), err
}
