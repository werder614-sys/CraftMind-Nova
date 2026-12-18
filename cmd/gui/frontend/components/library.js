import {message} from "../bridge.js";
import {locked} from "../store.js";
import {$, el, description, cover, feedback, controls, values} from "../view.js";

export function setupLibrary(api, store, choose, actions) {
  function mode(draft) {
    store.update({draft});
    $("draftHint").hidden = !draft;
    $("gameSetup").hidden = draft;
    $("gameMode").setAttribute("aria-pressed", String(!draft));
    $("emptyMode").setAttribute("aria-pressed", String(draft));
    feedback("error");
    $("name").focus();
  }

  function open(item) {
    if (locked(store.state)) return;
    $("createHeading").textContent = item ? "Настроить сборку" : "Создать сборку";
    $("creationMode").hidden = Boolean(item);
    $("name").readOnly = Boolean(item);
    if (item?.MC) choose(item);
    else $("name").value = item?.Name || (store.state.instances.length ? "" : "Nova Test");
    $("createDialog").showModal();
    mode(false);
    controls(store.state);
    $("name").select();
  }
  $("gameMode").onclick = () => mode(false);
  $("emptyMode").onclick = () => {
    if ($("name").value === "Nova Test") $("name").value = "";
    mode(true);
  };
  $("name").oninput = () => controls(store.state);
  $("create").onclick = () => open();
  $("play").onclick = () => {
    const item = store.state.instances.find(i => i.Name === store.state.active);
    if (item?.Status === "installed") actions.runGame(item, false);
  };

  const menu = $("tileMenu");
  let clicked;
  function hide() { menu.hidden = true; }
  document.addEventListener("pointerdown",e=>{ if (!menu.contains(e.target)) hide(); });
  document.addEventListener("keydown",e=>{ if (e.key==="Escape") hide(); });
  window.addEventListener("resize",hide);
  $("app").addEventListener("scroll",hide);
  function context(e,item) {
    e.preventDefault();
    if (locked(store.state) || store.state.refreshing) return;
    clicked = item;
    $("directPlay").disabled = item.Status!=="installed";
    $("rebuildTile").disabled = !["installed","project"].includes(item.Status);
    $("renameTile").disabled = item.Status==="unreadable";
    menu.hidden = false;
    menu.style.left = Math.max(0,Math.min(e.clientX,innerWidth-menu.offsetWidth-6))+"px";
    menu.style.top = Math.max(0,Math.min(e.clientY,innerHeight-menu.offsetHeight-6))+"px";
  }
  $("directPlay").onclick = () => {
    hide();
    store.update({active:clicked.Name});
    actions.runGame(clicked,false);
  };
  $("openTile").onclick = () => {
    hide();
    api.openInstance(store.state.libraryRoot,clicked.Name).catch(e=>feedback("libraryMessage",message(e),true));
  };
  $("renameTile").onclick = () => {
    hide();
    $("newTitle").value = clicked.DisplayName || clicked.Name;
    feedback("renameError");
    $("renameDialog").showModal();
    $("newTitle").select();
  };
  $("renameForm").onsubmit = async e => {
    e.preventDefault();
    const button = $("renameForm").querySelector("button");
    button.disabled = true;
    try {
      await api.rename(store.state.libraryRoot,clicked.Name,$("newTitle").value.trim());
      $("renameDialog").close();
      await refresh();
    } catch (e) { feedback("renameError",message(e),true); }
    finally {button.disabled=false;}
  };
  $("stopScan").onclick = () => api.cancelAnalysis();
  $("scanDialog").oncancel = e => { e.preventDefault(); api.cancelAnalysis(); };
  $("rebuildTile").onclick = async () => {
    hide();
    const item = clicked;
    if (item.Status==="project") {
      store.update({active:item.Name,page:"browse",showWishes:true});
      return;
    }
    $("scanProgress").textContent = "Проверяем установленные моды…";
    $("scanDialog").showModal();
    try {
      const editing = await api.inspect(store.state.libraryRoot,item.Name);
      store.query("wishes");
      store.update({editing,active:item.Name,page:"browse",showWishes:true,wishes:editing.Items || [],loadingWishes:false,savingWish:false,wishError:""});
    } catch (e) { feedback("libraryMessage",message(e),true); }
    finally { $("scanDialog").close(); }
  };

  function render(state) {
    hide();
    $("count").textContent = state.instances.length;
    $("instances").replaceChildren();
    for (const item of state.instances) {
      const active = item.Name === state.active;
      const tile = el("article", "tile");
      const label = item.DisplayName || item.Name;
      tile.oncontextmenu = e => context(e,item);
      tile.dataset.active = active;
      tile.dataset.type = item.Pack ? "pack" : item.Status === "project" ? "project" : item.Loader;
      const pick = el("button", "pick");
      pick.setAttribute("aria-label", "Выбрать · " + label);
      pick.setAttribute("aria-pressed", String(active));
      const art = el("span", "tile-art");
      art.append(cover(item.Pack?.Icon, item.Name));
      if (active) art.append(el("span", "tick", "✓"));
      const text = el("span", "tile-text");
      text.append(el("strong", "", label), el("small", "", description(item)));
      if (item.Pack) text.append(el("small", "", item.Pack.Author + " · " + item.Pack.Number));
      else if (!["installed","project","unreadable"].includes(item.Status)) text.append(el("small", "danger", "Установка не завершена"));
      pick.append(art, text);
      pick.onclick = () => {
        feedback("playError");
        store.update({active: item.Name});
      };
      tile.append(pick);
      const buttons = el("div", "tile-actions");
      if (item.Status !== "unreadable" && !item.Pack) {
        const config = el("button", "text-button", item.Status === "installed" ? "Настроить" : "Установить");
        config.onclick = () => { pick.click(); open(item); };
        buttons.append(config);
      }
      if (item.Status === "installed") {
        const check = el("button", "text-button", "Проверить");
        check.dataset.check = "";
        check.hidden = !active;
        check.setAttribute("aria-label", "Проверить · " + item.Name);
        check.onclick = () => actions.runGame(item,true);
        buttons.append(check);
      }
      tile.append(buttons);
      $("instances").append(tile);
    }
    feedback("libraryMessage", state.instances.length ? "" : "Создайте первый проект или найдите готовый модпак в обзоре.");
  }

  store.subscribe((state, last) => {
    if (state.instances !== last.instances || state.active !== last.active) render(state);
  });
  async function refresh(preferred = "") {
    const current = store.query("library");
    const root = values().Root;
    store.update({refreshing:true});
    feedback("libraryMessage", "Обновляем библиотеку…");
    try {
      const instances = await api.instances(root);
      if (!current()) return;
      const previous = root === store.state.libraryRoot ? store.state.active : "";
      const active = [preferred,previous].find(n => instances.some(i => i.Name === n)) || instances[0]?.Name || "";
      store.update({instances, active, libraryRoot:root, editing:root===store.state.libraryRoot && active===store.state.active ? store.state.editing : null});
    } catch (e) {
      if (!current()) return;
      store.update({instances:[],active:"",libraryRoot:"",editing:null});
      feedback("libraryMessage",message(e),true);
    } finally { if (current()) store.update({refreshing:false}); }
  }
  $("refresh").onclick = () => refresh();
  return refresh;
}
