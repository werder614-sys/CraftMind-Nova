(async () => {
  const byId = id => document.getElementById(id);
  async function until(predicate, label) {
    for (let i = 0; i < 250; i++) {
      if (await predicate()) return;
      await new Promise(resolve => setTimeout(resolve, 40));
    }
    throw new Error(label + " · " + ["status", "error", "catalogMessage", "accountMessage", "diagnostic","buildStatus","libraryMessage","searchMessage"]
      .map(id => byId(id)?.textContent).join(" / "));
  }

  let result = "ok";
  try {
    await until(() => !byId("start").disabled &&
      document.querySelector('[aria-label="Выбрать · Smoke"]'), "initial state");
    if (getComputedStyle(document.querySelector(".tiles")).display !== "grid" ||
        !document.querySelector('[aria-label="Проверить · Smoke"]') ||
        byId("ver").value !== "0.16.10" || !byId("root").value) throw new Error("resources or bindings");
    const api = window.go.main.App;
    const accountEvents = [];
    const offAccounts = window.runtime.EventsOn("nova:accounts", s => accountEvents.push(s));
    const idle = () => !byId("accountFields").disabled;
    const name = () => byId("player").value;
    const selectAccount = id => {
      byId("account").value = id;
      byId("account").dispatchEvent(new Event("change"));
    };
    byId("identity").click();
    byId("signIn").click();
    await until(() => !byId("cancelAccount").hidden && !byId("cancelAccount").disabled &&
      byId("start").disabled && window.go.main.NativeProbe.BrowserWaiting(), "browser pending");
    byId("cancelAccount").click();
    await until(() => idle() && byId("cancelAccount").hidden &&
      accountEvents.some(s => s.Code === "consent_canceled"), "cancel sign-in");
    byId("signIn").click();
    await until(() => idle() && name() === "NovaTest" && byId("avatar").naturalWidth === 64 &&
      byId("license").textContent === "Доступ по подписке", "mock sign-in and avatar");
    const id = byId("account").value;
    if (!id || !byId("nickname").disabled || byId("skinModel").textContent !== "Slim · Плащ") {
      throw new Error("profile presentation");
    }
    byId("refreshAccount").click();
    await until(() => idle() && name() === "NovaUpdated" &&
      byId("license").textContent === "Лицензия подтверждена", "profile refresh");
    byId("signOut").click();
    await until(() => idle() && byId("signOut").hidden && !byId("reauthorize").hidden &&
      byId("account").value === id, "local sign-out");
    byId("reauthorize").click();
    await until(() => idle() && !byId("signOut").hidden && byId("account").options.length === 2, "reauthorize");
    byId("signIn").click();
    await until(() => idle() && name() === "SecondUser" && byId("account").options.length === 3 &&
      byId("skinModel").textContent === "Classic", "add second account");
    const second = byId("account").value;
    if (!second || second === id) throw new Error("ambiguous saved profiles");
    selectAccount(id);
    await until(() => idle() && name() === "NovaUpdated", "switch to first account");
    selectAccount(second);
    await until(() => idle() && name() === "SecondUser", "switch to second account");
    byId("signIn").click();
    await until(() => idle() && accountEvents.some(s => s.Code === "no_license") &&
      byId("accountMessage").dataset.state === "error", "missing entitlement");
    if (byId("account").value !== second || byId("account").options.length !== 3) {
      throw new Error("failed sign-in changed saved selection");
    }
    byId("removeAccount").click();
    byId("deleteAccount").click();
    await until(() => idle() && !name() && byId("account").options.length === 2, "keep first account");
    selectAccount(id);
    await until(() => idle() && name() === "NovaUpdated", "restore remaining account");
    selectAccount("");
    await until(() => idle() && !name() && !byId("nickname").disabled, "select demo");
    selectAccount(id);
    await until(() => idle() && name() === "NovaUpdated" && byId("license").dataset.state === "ready", "restore account");
    byId("removeAccount").click();
    if (byId("confirmRemove").hidden) throw new Error("missing confirmation");
    byId("keepAccount").click();
    if (!byId("confirmRemove").hidden || byId("account").value !== id) throw new Error("keep account");
    if (JSON.stringify([accountEvents, await api.Initial()]).includes("native-fixture-")) {
      throw new Error("credential crossed the Wails boundary");
    }
    byId("removeAccount").click();
    byId("deleteAccount").click();
    await until(() => idle() && !name() && byId("account").options.length === 1 &&
      !byId("nickname").disabled && byId("avatar").hidden, "remove account");
    offAccounts();
    try {
      await api.Instances("relative");
      throw new Error("invalid path accepted");
    } catch (e) {
      if (!String(e).includes("путь")) throw e;
    }
    byId("nickname").value = "--bad";
    byId("play").click();
    if (!byId("playError").textContent.includes("16")) throw new Error("invalid nickname accepted");

    const events = [];
    const off = window.runtime.EventsOn("nova:status", s => events.push(s));
    // The test profile deliberately lacks game/JVM arguments. Both paths
    // must reach Go and surface a preparation error without starting Java.
    byId("nickname").value = "NovaTest";
    byId("memory").value = "1024";
    for (const [label, action] of [["Проверить", "check"], ["Играть", "play"]]) {
      const button = () => action === "play" ? byId("play") : document.querySelector('[aria-label="' + label + ' · Smoke"]');
      await until(() => button() && !button().disabled, action + " enabled");
      if(action==="play") {
        await until(()=>!byId("refresh").disabled,"ready for context menu");
        await api.CreateProject(byId("root").value,"Other");
        byId("refresh").click();
        await until(()=>!byId("refresh").disabled && document.querySelector('[aria-label="Выбрать · Other"]'),"other project");
        document.querySelector('[aria-label="Выбрать · Other"]').click();
        document.querySelector('[aria-label="Выбрать · Smoke"]').dispatchEvent(new MouseEvent("contextmenu",{bubbles:true}));
        if (byId("tileMenu").hidden) throw new Error("menu closed");
        byId("directPlay").click();
        if (byId("selection").textContent!=="Smoke")throw new Error("wrong play target");
      } else button().click();
      await until(() => events.some(s => s.Action === action && s.Result === "error" && !s.PID) &&
        byId("journal").open && byId("diagnostic").textContent, action + " error");
    }
    await until(() => !byId("start").disabled, "ready after preparation error");
    function openInstaller() {
      byId("create").click();
      if (!byId("createDialog").open) throw new Error("creation dialog");
      byId("name").value = "Nova Test";
      byId("name").dispatchEvent(new Event("input"));
    }
    openInstaller();
    byId("loader").value = "vanilla";
    byId("loader").dispatchEvent(new Event("change"));
    if (!byId("versionRow").hidden || !byId("modsRow").hidden) throw new Error("loader selection");
    byId("start").click();
    await until(() => events.some(s => s.Overall.Phase === "downloading") &&
      !byId("cancel").hidden && byId("start").disabled, "download event");
    byId("cancel").click();
    await until(() => byId("status").dataset.state === "canceled" && !byId("start").disabled, "cancel");
    openInstaller();
    byId("start").click();
    await until(() => byId("status").dataset.state === "installed" &&
      document.querySelector('[aria-label="Выбрать · Nova Test"]') && !byId("start").disabled, "install");
    if (!events.some(s => s.Overall.Retry === 2 && s.Overall.WaitMS > 0)) throw new Error("missing automatic retry");
    if (byId("percent").textContent !== "100%") throw new Error("final progress");
    openInstaller();
    byId("start").click();
    await until(() => events.some(s => s.Result === "installed" && s.Overall.Cached === 1)
      && byId("cached").textContent === "1", "cache event");
    off();
    await until(() => !byId("create").disabled, "ready after retry");
    byId("create").click();
    byId("emptyMode").click();
    byId("name").value = "Draft";
    byId("name").dispatchEvent(new Event("input"));
    byId("start").click();
    await until(() => byId("selection").textContent === "Draft" && byId("play").disabled, "draft created");
    byId("navBrowse").click();
    byId("wishTab").click();
    await until(() => byId("wishCount").textContent === "0" && byId("target").textContent.includes("Draft")
      && byId("filters").hidden && !byId("browse").hidden, "project wishlist");
    byId("wishTab").click();
    await until(() => document.querySelector(".result .quiet:enabled"), "catalog");
    const openFrom=async selector=>{
      document.querySelector(selector).click();
      await until(()=>byId("projectDialog").open && document.querySelector("#projectBody table"),"project "+selector);
    };
    byId("query").value="Sample";
    const top=byId("app").scrollTop;
    await openFrom(".result strong");
    const tabs=document.querySelectorAll("#projectBody .segmented button");
    tabs[1].click();
    if(!document.querySelector(".detailPane img"))throw new Error("gallery");
    tabs[2].click();
    await until(()=>document.querySelector(".markdown h2"),"changelog");
    tabs[3].click();
    await until(()=>document.querySelector(".detailPane .text-button"),"version dependencies");
    document.querySelector(".detailPane .text-button").click();
    await until(()=>document.querySelector("#projectBody table"),"related project");
    byId("backProject").click();
    if(!document.querySelector(".detailPane .text-button"))throw new Error("related back");
    byId("backProject").click();
    if(byId("query").value!=="Sample"||byId("app").scrollTop!==top)throw new Error("catalog lost");
    document.querySelector(".result .quiet").click();
    await until(() => byId("wishCount").textContent === "1", "added");
    byId("wishTab").click();
    await until(() => document.querySelector(".wish select:enabled"), "unassigned");
    await openFrom(".wish strong");
    byId("backProject").click();
    byId("analyze").click();
    await until(()=>document.querySelector(".recommended .quiet"),"automatic unassigned");
    document.querySelector(".recommended .quiet").click();
    await openFrom(".verdict-head strong");
    byId("backProject").click();
    if (!byId("review")) throw new Error("missing automatic plan");
    document.querySelector("#builder .close").click();
    const role = document.querySelector(".wish select");
    role.value = "core";
    role.dispatchEvent(new Event("change"));
    await until(() => document.querySelector('[data-role="core"] .wish select:enabled'), "classification");
    byId("analyze").click();
    await until(()=>byId("buildStatus").textContent.includes("Неполный анализ") && document.querySelector("#verdicts > button"),"incomplete port search");
    if (document.querySelector(".recommended")) throw new Error("recommended a partial result");
    document.querySelector("#verdicts > button").click();
    await until(()=>document.querySelector(".recommended .quiet"),"automatic core retry");
    if (byId("wishCount").textContent !== "1") throw new Error("retry changed wishlist");
    byId("manual").click();
    await until(() => !byId("resolve").disabled && byId("buildVersion").value, "target");
    byId("resolve").click();
    await until(() => byId("review") && !byId("resolve").disabled, "manual verdict");
    document.querySelector("#builder .close").click();
    byId("navLibrary").click();
    const menuFor = name => document.querySelector('[aria-label="Выбрать · '+name+'"]').dispatchEvent(new MouseEvent("contextmenu",{bubbles:true,clientX:innerWidth-1,clientY:innerHeight-1}));
    menuFor("Draft");
    document.body.dispatchEvent(new Event("pointerdown",{bubbles:true}));
    if(!byId("tileMenu").hidden)throw new Error("outside click");
    menuFor("Draft");
    if (byId("tileMenu").hidden || byId("tileMenu").getBoundingClientRect().right>innerWidth) throw new Error("active menu");
    document.dispatchEvent(new KeyboardEvent("keydown",{key:"Escape"}));
    if(!byId("tileMenu").hidden) throw new Error("escape");
    menuFor("Nova Test");
    byId("renameTile").click();
    byId("newTitle").value="Renamed";
    document.querySelector("#renameForm button").click();
    await until(()=>document.querySelector('[aria-label="Выбрать · Renamed"]') && byId("selection").textContent==="Draft","rename inactive");
    menuFor("Smoke");
    byId("rebuildTile").click();
    await until(()=>!byId("working").hidden && byId("wishCount").textContent==="0","isolated edit");
    byId("wishTab").click();
    document.querySelector(".result .quiet").click();
    if(byId("wishCount").textContent!=="1")throw new Error("add to edit");
    byId("wishTab").click();
    byId("analyze").click();
    await until(()=>byId("review"),"current target");
    byId("review").click();
    if(!byId("plan").textContent.includes("x.jar"))throw new Error("preview");
    document.querySelector("#builder .close").click();
    document.querySelector(".wish .danger").click();
    if(byId("wishCount").textContent!=="0")throw new Error("remove from edit");
    byId("navLibrary").click();
    document.querySelector('[aria-label="Выбрать · Smoke"]').click();
    await until(() => byId("selection").textContent === "Smoke" && !byId("play").disabled
      && document.querySelectorAll('.tile[data-active="true"]').length === 1, "single selection");
  } catch (error) {
    result = String(error);
  }
  await window.go.main.NativeProbe.Finish(result);
  window.runtime.Quit();
})();
