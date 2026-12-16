(async () => {
  const byId = id => document.getElementById(id);
  async function until(predicate, label) {
    for (let i = 0; i < 250; i++) {
      if (predicate()) return;
      await new Promise(resolve => setTimeout(resolve, 40));
    }
    throw new Error(label + " · " + ["status", "error", "catalogMessage", "diagnostic"]
      .map(id => byId(id)?.textContent).join(" / "));
  }

  let result = "ok";
  try {
    await until(() => byId("build").textContent.endsWith("-wails") && !byId("start").disabled &&
      document.querySelector('[aria-label="Играть · Smoke"]'), "initial state");
    if (getComputedStyle(document.querySelector(".layout")).display !== "grid" ||
        !document.querySelector('[aria-label="Проверить · Smoke"]') ||
        byId("ver").value !== "0.16.10" || !byId("root").value) throw new Error("resources or bindings");
    const api = window.go.main.App;
    try {
      await api.Instances("relative");
      throw new Error("invalid path accepted");
    } catch (e) {
      if (!String(e).includes("путь")) throw e;
    }
    byId("nickname").value = "--bad";
    document.querySelector(".play").click();
    if (!byId("playError").textContent.includes("16")) throw new Error("invalid nickname accepted");

    const events = [];
    const off = window.runtime.EventsOn("nova:status", s => events.push(s));
    // The test profile deliberately lacks game/JVM arguments. Both paths
    // must reach Go and surface a preparation error without starting Java.
    byId("nickname").value = "NovaTest";
    byId("memory").value = "1024";
    for (const [label, action] of [["Проверить", "check"], ["Играть", "play"]]) {
      const button = () => document.querySelector('[aria-label="' + label + ' · Smoke"]');
      await until(() => button() && !button().disabled, action + " enabled");
      button().click();
      await until(() => events.some(s => s.Action === action && s.Result === "error" && !s.PID) &&
        byId("journal").open && byId("diagnostic").textContent, action + " error");
    }
    await until(() => !byId("start").disabled, "ready after preparation error");
    byId("loader").value = "vanilla";
    byId("loader").dispatchEvent(new Event("change"));
    if (!byId("versionRow").hidden || !byId("modsRow").hidden) throw new Error("loader selection");
    byId("start").click();
    await until(() => events.some(s => s.Overall.Phase === "downloading") &&
      !byId("cancel").hidden && byId("start").disabled, "download event");
    byId("cancel").click();
    await until(() => byId("status").dataset.state === "canceled" && !byId("start").disabled, "cancel");
    byId("start").click();
    await until(() => byId("status").dataset.state === "installed" &&
      document.querySelector('[aria-label="Играть · Nova Test"]') && !byId("start").disabled, "install");
    if (byId("percent").textContent !== "100%") throw new Error("final progress");
    byId("start").click();
    await until(() => events.some(s => s.Result === "installed" && s.Overall.Cached === 1)
      && byId("cached").textContent === "1", "cache event");
    off();
  } catch (error) {
    result = String(error);
  }
  await window.go.main.NativeProbe.Finish(result);
  if (result === "ok") byId("quit").click();
  else window.runtime.Quit();
})();
