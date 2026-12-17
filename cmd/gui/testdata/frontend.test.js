import test from "node:test";
import assert from "node:assert/strict";
import {desktop, message} from "../frontend/bridge.js";
import {createStore, locked} from "../frontend/store.js";

test("the newest event wins over a late binding response", () => {
  const store = createStore();
  const updates = [];
  const off = store.subscribe(s => updates.push(s.job?.Revision));
  store.update({ready: true});
  store.receive({ID: 1, Revision: 7, Busy: true});
  assert.equal(locked(store.state), true);
  store.receive({ID: 1, Revision: 9, Busy: false, Result: "installed"});
  store.receive({ID: 1, Revision: 8, Busy: true});
  store.receive({ID: 1, Revision: 9, Busy: false});
  assert.equal(locked(store.state), false);
  assert.equal(store.state.job.Result, "installed");
  off();
  store.receive({ID: 2, Revision: 10, Busy: true});
  assert.deepEqual(updates, [undefined, 7, 9]);
});

test("late library and version responses cannot overwrite a new selection", () => {
  const store = createStore();
  const old = store.query("versions");
  const library = store.query("library");
  const current = store.query("versions");
  assert.equal(old(), false);
  assert.ok(current() && library());
  store.update({closing: true});
  store.receive({ID: 1, Revision: 1, Busy: true});
  assert.equal(store.state.job, null);
  assert.equal(current() || library(), false);
});

test("the native adapter separates closing, canceling preparation and stopping a PID", async () => {
  const calls = [];
  const host = {
    go: {main: {App: {
      Cancel: id => calls.push(["cancel", id]),
      Stop: (id, pid) => calls.push(["stop", id, pid]),
      Loaders: (mc, loader) => calls.push(["loaders", mc, loader]),
      Check: request => calls.push(["check", request]),
      Play: request => calls.push(["play", request])
    }}},
    runtime: {
      EventsOn(name, callback) {
        callback(name);
        return () => calls.push("off");
      },
      Quit() { calls.push("quit"); }
    }
  };
  const api = desktop(host);
  const off = api.onStatus(name => calls.push(name));
  const req = {Name: "Nova Test"};
  await api.loaders("1.21.1", "fabric");
  await api.check(req);
  await api.interrupt({ID: 1, PID: 0});
  await api.play(req);
  await api.interrupt({ID: 2, PID: 13});
  off();
  api.quit();
  assert.deepEqual(calls, ["nova:status", ["loaders", "1.21.1", "fabric"],
    ["check", req], ["cancel", 1], ["play", req], ["stop", 2, 13], "off", "quit"]);
});

test("missing Wails runtime and rejected promises surface readable errors", () => {
  assert.throws(() => desktop({}), /Wails/);
  assert.equal(message("Сбой"), "Сбой");
  assert.equal(message(new Error("Сбой")), "Сбой");
  assert.ok(message(null));
});

import {playerRequest, selected} from "../frontend/store.js";
import {licenseText} from "../frontend/components/accounts.js";

test("account events cannot roll back a newer selection or supply player credentials", () => {
  const store = createStore();
  const a = {Profile: {Name: "Example", UUID: "profile-a"}, SignedIn: true, License: "subscription"};
  store.update({ready: true});
  store.receiveAccounts({Revision: 1, Busy: true, View: {Active: "", Accounts: []}});
  assert.equal(locked(store.state), true);
  store.receiveAccounts({Revision: 3, Busy: false, View: {Active: a.Profile.UUID, Accounts: [a]}});
  store.receiveAccounts({Revision: 2, Busy: true, View: {Active: "", Accounts: []}});
  assert.equal(locked(store.state), false);
  assert.equal(selected(store.state), a);
  assert.deepEqual(playerRequest(store.state, "Ignored"), {AccountID: "profile-a", Nickname: ""});
  assert.equal(licenseText(a, true), "Доступ по подписке");
  assert.equal(licenseText(a, false), "Лицензия не проверена");
  for (const bad of [{...a, SignedIn: false}, {...a, License: "missing"}]) {
    const view = {Accounts: [bad], Active: "profile-a"};
    assert.equal(playerRequest({accounts: {View: view}}, "Sample"), null);
  }
  store.receiveAccounts({Revision: 4, Busy: false, View: {Active: "", Accounts: [a]}});
  assert.deepEqual(playerRequest(store.state, "Sample"), {AccountID: "", Nickname: "Sample"});
});

test("desktop account bindings expose local IDs only", () => {
  const calls = [];
  const App = {};
  for (const name of ["SignIn", "RefreshAccount", "SignOut", "SelectAccount", "RemoveAccount", "CancelAccount"]) {
    App[name] = (...args) => calls.push([name, ...args]);
  }
  const api = desktop({go: {main: {App}}, runtime: {EventsOn: event => calls.push([event])}});
  api.onAccounts(() => {});
  api.signIn("");
  api.selectAccount("a");
  api.refreshAccount("a");
  api.signOut("a");
  api.signIn("a");
  api.cancelAccount(5);
  api.removeAccount("a");
  assert.deepEqual(calls, [["nova:accounts"], ["SignIn", ""], ["SelectAccount", "a"], ["RefreshAccount", "a"],
    ["SignOut", "a"], ["SignIn", "a"], ["CancelAccount", 5], ["RemoveAccount", "a"]]);
});

import {includesItem} from "../frontend/components/browse.js";

test("wishlist identity includes the provider and ignores mutable titles", () => {
  const item = {Source: "modrinth", ID: "123", Title: "Title"};
  assert.ok(includesItem([item], {...item, Title: "Updated"}));
  assert.equal(includesItem([item], {...item, Source: "curseforge"}), false);
  assert.equal(includesItem([item], {...item, ID: "456"}), false);
});

import {groups} from "../frontend/components/baskets.js";
test("five local categories and unassigned mods are independent of pack bookmarks", () => {
  const item = {Kind:"mod"};
  const g = groups([item, {...item,Role:"core"}, {Kind:"modpack"}]);
  assert.equal(Object.keys(g).length,6);
  assert.deepEqual(g[""],[item]);
  assert.equal(g.core.length,1);
  assert.equal(g.addon.length,0);
});
