import {locked, playerRequest} from "./store.js";

export const $ = id => document.getElementById(id);
export const numbers = new Intl.NumberFormat("ru-RU");
export const loaders = {fabric: "Fabric", quilt: "Quilt", forge: "Forge", neoforge: "NeoForge", vanilla: "Vanilla"};

export function feedback(id, message = "", isError = false) {
  $(id).textContent = message;
  $(id).dataset.state = isError ? "error" : "";
}

export function values() {
  const loader = $("loader").value;
  return {
    Name: $("name").value.trim(), Root: $("root").value.trim(), MC: $("mc").value,
    Loader: loader, Version: loader === "vanilla" ? "" : $("ver").value,
    Mods: loader === "fabric" && $("mods").checked, JavaPath: $("javaPath").value.trim()
  };
}

export function controls(state) {
  const r = values();
  const disabled = locked(state);
  $("fields").disabled = disabled;
  $("playFields").disabled = disabled;
  $("refresh").disabled = disabled || state.refreshing;
  $("create").disabled = $("preferences").disabled = disabled;
  $("catalog").disabled = state.catalogLoading;
  $("ver").disabled = state.versionsLoading || r.Loader === "vanilla";
  $("start").disabled = disabled || !r.Name || !r.Root || (!state.draft &&
    (state.catalogLoading || state.versionsLoading || !r.MC || (r.Loader !== "vanilla" && !r.Version)));
  const existing = state.instances.find(i => i.Name === r.Name);
  $("action").textContent = state.draft ? "Создать проект" :
    existing && existing.Status !== "project" ? "Проверить и дозагрузить" : "Установить сборку";
  $("cancel").disabled = state.interrupting || state.job?.Canceling || state.job?.Overall.Phase === "starting";
  const item = state.instances.find(i => i.Name === state.active);
  const blocked = disabled || state.libraryRoot !== r.Root || !playerRequest(state, "") || item?.Status !== "installed";
  $("play").disabled = Boolean(blocked);
  $("selection").textContent = item?.DisplayName || item?.Name || "Выберите сборку";
  $("gameInfo").textContent = item ? description(item) : "";
  for (const button of $("instances").querySelectorAll("button")) {
    button.disabled = disabled || state.libraryRoot !== r.Root || (button.hasAttribute("data-check") && blocked);
  }
  $("installPack").disabled = disabled || !$("release").value || !$("packName").value.trim();
}

export function description(item) {
  if (item.Status === "project") return "Пустой проект";
  if (item.Status === "unreadable") return "Ошибка чтения";
  return [item.MC, loaders[item.Loader], item.Version].filter(Boolean).join(" · ");
}

export function el(tag, className = "", text = "") {
  const node = document.createElement(tag);
  node.className = className;
  node.textContent = text;
  return node;
}

export function cover(icon, label) {
  const box = el("span", "cover");
  box.innerHTML = '<svg aria-hidden="true"><use href="#cube"/></svg>';
  if (/^https:\/\/(cdn\.modrinth\.com|media(filez)?\.forgecdn\.net)\//.test(icon || "")) {
    const img = el("img");
    img.alt = label;
    img.referrerPolicy = "no-referrer";
    img.onload = () => box.replaceChildren(img);
    img.src = icon;
  }
  return box;
}
