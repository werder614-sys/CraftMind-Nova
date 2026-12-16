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
