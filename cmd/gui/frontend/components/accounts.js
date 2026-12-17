import {message} from "../bridge.js";
import {locked, selected} from "../store.js";
import {$, feedback} from "../view.js";

const stages = {
  starting: "Подготавливаем аккаунт…", browser: "Завершите вход в Microsoft в системном браузере.",
  renew: "Обновляем сессию Microsoft…", xbox: "Проверяем профиль Xbox…",
  minecraft: "Подключаемся к Minecraft Services…", license: "Проверяем лицензию Java Edition…",
  profile: "Загружаем профиль Minecraft…", skin: "Обновляем скин…", saving: "Сохраняем профиль…"
};
const success = {
  login: "Вход выполнен.", refresh: "Профиль и скин обновлены.", logout: "Вы вышли из аккаунта на этом устройстве.",
  remove: "Аккаунт удалён из лаунчера. Сборки и миры сохранены."
};

export function licenseText(item, verified) {
  if (!item) return "Демоверсия · локальный ник";
  if (!item.SignedIn) return "Требуется повторный вход";
  if (item.License === "missing") return "Нет доступа к Java Edition";
  if (!verified) return "Лицензия не проверена";
  return item.License === "subscription" ? "Доступ по подписке" : "Лицензия подтверждена";
}

function render(state, previous) {
  const snapshot = state.accounts;
  if (!snapshot) return;
  const {View: view, Action, Busy, Stage} = snapshot;
  const item = selected(state);
  const id = view.Active;
  const disabled = locked(state);
  $("accountFields").disabled = disabled || !snapshot.Available;
  const confirming = Boolean(id && state.confirmRemoval === id);
  $("confirmRemove").hidden = !confirming;
  $("removeQuestion").textContent = confirming ? "Удалить локальный профиль " + item.Profile.Name + " и его сессию?" : "";
  $("cancelAccount").disabled = state.accountSending;
  $("cancelAccount").hidden = !Busy || Stage === "saving" || ["logout", "remove"].includes(Action);
  const error = state.accountError || snapshot.Error;
  const text = Busy ? stages[Stage] || stages.starting : error || success[Action] || "";
  feedback("accountMessage", text, Boolean(error && !Busy));
  $("activeUser").textContent = item?.Profile.Name || $("nickname").value || "Деморежим";
  $("edition").dataset.state = Busy || state.job?.Overall?.Phase === "account" ? "" :
    item?.SignedIn && item.License === "missing" ? "error" : item?.SignedIn && view.Verified ? "ready" : "";
  $("edition").title = licenseText(item, view.Verified);
  if (snapshot === previous.accounts) return;

  const choices = [new Option("Деморежим", "")];
  for (const entry of view.Accounts || []) {
    choices.push(new Option(entry.Profile.Name + (entry.SignedIn ? "" : " · вход"), entry.Profile.UUID));
  }
  $("account").replaceChildren(...choices);
  $("account").value = id;
  $("signIn").textContent = view.Accounts?.length ? "Добавить Microsoft-аккаунт" : "Войти через Microsoft";
  $("refreshAccount").hidden = $("signOut").hidden = !item?.SignedIn;
  $("reauthorize").hidden = $("removeAccount").hidden = !item;
  $("license").textContent = licenseText(item, view.Verified);
  $("license").dataset.state = view.Verified ? "ready" : item?.License === "missing" ? "error" : "";
  const icon = item?.Avatar?.PNG;
  $("avatar").hidden = !icon;
  $("avatarDefault").toggleAttribute("hidden", Boolean(icon));
  if (icon) $("avatar").src = "data:image/png;base64," + icon;
  else $("avatar").removeAttribute("src");

  $("demoIdentity").hidden = $("nickname").disabled = Boolean(item);
  $("onlineIdentity").hidden = !item;
  $("player").value = item?.Profile.Name || "";
  const model = item?.Profile.Skin.Variant;
  const description = model === "SLIM" ? "Slim" : model === "CLASSIC" ? "Classic" : "Стандартный скин";
  $("skinModel").textContent = item ? description + (item.Profile.Cape.URL ? " · Плащ" : "") : "";
  feedback("playError");
}

export function setupAccounts(api, store) {
  store.subscribe((state, previous) => {
    if (state.job?.Overall?.Phase !== previous.job?.Overall?.Phase || state.accounts !== previous.accounts || locked(state) !== locked(previous) ||
        state.confirmRemoval !== previous.confirmRemoval || state.accountError !== previous.accountError ||
        state.accountSending !== previous.accountSending) render(state, previous);
  });

  async function send(call, cancel = false) {
    if (store.state.accountSending || (!cancel && locked(store.state))) return;
    store.update({accountSending: true, accountError: "", confirmRemoval: ""});
    try {
      store.receiveAccounts(await call());
    } catch (error) {
      store.update({accountError: message(error)});
      $("account").value = store.state.accounts.View.Active;
    } finally {
      store.update({accountSending: false});
    }
  }

  function menu(open) {
    $("accountMenu").hidden = !open;
    $("identity").setAttribute("aria-expanded", String(open));
  }
  $("identity").onclick = () => menu($("accountMenu").hidden);
  $("nickname").oninput = () => $("activeUser").textContent = $("nickname").value || "Деморежим";
  document.addEventListener("click", e => {
    if (!e.target.closest(".profile") && !store.state.accounts?.Busy) menu(false);
  });
  document.addEventListener("keydown", e => {
    if (e.key === "Escape" && !store.state.accounts?.Busy) menu(false);
  });
  store.subscribe((state, last) => {
    if (state.accounts !== last.accounts && (state.accounts?.Busy || state.accounts?.Error)) menu(true);
  });
  const active = () => store.state.accounts.View.Active;
  $("signIn").onclick = () => send(() => api.signIn(""));
  $("reauthorize").onclick = () => send(() => api.signIn(active()));
  $("account").onchange = () => {
    const id = $("account").value;
    $("account").value = active();
    return send(() => api.selectAccount(id));
  };
  $("refreshAccount").onclick = () => send(() => api.refreshAccount(active()));
  $("signOut").onclick = () => send(() => api.signOut(active()));
  $("removeAccount").onclick = () => {
    store.update({confirmRemoval: active()});
    $("keepAccount").focus();
  };
  $("keepAccount").onclick = () => store.update({confirmRemoval: ""});
  $("deleteAccount").onclick = () => {
    const id = store.state.confirmRemoval;
    if (id && id === active()) return send(() => api.removeAccount(id));
  };
  $("cancelAccount").onclick = () => send(() => api.cancelAccount(store.state.accounts.ID), true);
}
