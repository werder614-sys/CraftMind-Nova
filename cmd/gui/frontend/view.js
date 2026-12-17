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
  $("quit").disabled = state.closing;
  $("refresh").disabled = disabled || state.refreshing;
  $("catalog").disabled = state.catalogLoading;
  $("ver").disabled = state.versionsLoading || r.Loader === "vanilla";
  $("start").disabled = disabled || state.catalogLoading || state.versionsLoading ||
    !r.Name || !r.Root || !r.MC || (r.Loader !== "vanilla" && !r.Version);
  $("action").textContent = state.instances.some(i => i.Name === r.Name) ? "Проверить и дозагрузить" : "Установить сборку";
  $("cancel").disabled = state.interrupting || state.job?.Canceling || state.job?.Overall.Phase === "starting";
  const blocked = !playerRequest(state, "");
  for (const button of $("instances").querySelectorAll("button")) {
    button.disabled = disabled || state.libraryRoot !== r.Root || button.dataset.invalid === "true" ||
      (blocked && Boolean(button.closest(".game-actions")));
  }
}
