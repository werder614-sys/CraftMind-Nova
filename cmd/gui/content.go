package main

import (
	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/content"
	"craftmind.local/nova/internal/launcher"
)

func (a *App) Search(q content.Query) (content.Page, error) { return a.service.Search(q) }
func (a *App) PackVersions(id, mc, loader string) ([]content.Release, error) {
	return a.service.PackVersions(id, mc, loader)
}
func (a *App) InstallPack(r install.PackRequest) (launcher.Status, error) {
	err := a.service.InstallPack(r)
	return a.service.Status(), err
}
func (a *App) CreateProject(dir, name string) error { return a.service.CreateProject(dir, name) }
func (a *App) Wishlist(dir, name string) ([]content.Item, error) {
	return install.Wishlist(dir, name, nil, false)
}
func (a *App) ChangeWishlist(dir, name string, item content.Item, remove bool) ([]content.Item, error) {
	return install.Wishlist(dir, name, &item, remove)
}
func (a *App) EditWish(dir, name string, item content.Item) ([]content.Item, error) {
	return install.EditWish(dir, name, item)
}

func (a *App) Details(id, pin string) (content.Details, error) { return a.service.Details(id, pin) }
func (a *App) Editions(id string) ([]content.Edition, error)   { return a.service.Editions(id) }
func (a *App) Notes(id, v string) ([]content.Part, error)      { return a.service.Notes(id, v) }
