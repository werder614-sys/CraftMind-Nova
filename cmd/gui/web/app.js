"use strict";

const $ = id => document.getElementById(id);
const numbers = new Intl.NumberFormat("ru-RU");
const mib = new Intl.NumberFormat("ru-RU", {minimumFractionDigits: 2, maximumFractionDigits: 2});
const loaders = {fabric: "Fabric", quilt: "Quilt", forge: "Forge", neoforge: "NeoForge", vanilla: "Vanilla"};
const labels = {
  installed: "Установлена", installing: "Не завершена", error: "Ошибка",
  canceled: "Отменена", unreadable: "Ошибка чтения"
};
const phases = {
  preparing: "Получаем метаданные…", checking: "Проверяем кэш…",
  downloading: "Загружаем файлы…", installing: "Сохраняем сборку…",
  processing: "Работает установщик загрузчика…", java: "Проверяем Java…",
  "java-preparing": "Подбираем Java…", "java-checking": "Проверяем файлы Java…",
  "java-downloading": "Загружаем Java…", "java-installing": "Устанавливаем Java…",
  natives: "Готовим библиотеки…", starting: "Запускаем игру…", running: "Игра запущена"
};
const results = {
  installed: "Файлы установлены", canceled: "Операция отменена", error: "Ошибка",
  ready: "Сборка готова к запуску", exited: "Игра завершена", stopped: "Игра остановлена"
};
let ready = false, busy = false, sending = false, closed = false;
let catalogLoading = false, versionsLoading = false, refreshing = false;
let versionRequest = 0, libraryRequest = 0, pollTimer;
let instances = [];
let running = false, scanning = false, libraryRoot = "";

async function api(url, data) {
  const options = data === undefined ? {} : {
    method: "POST",
    headers: {"Content-Type": "application/json", "X-Nova-Request": "1"},
    body: JSON.stringify(data)
  };
  let response;
  try {
    response = await fetch(url, options);
  } catch {
    throw new Error("Нет связи с приложением. Если оно закрыто, откройте CRAFTMIND nova снова.");
  }
  const value = await response.json().catch(() => null);
  if (!response.ok || value === null) throw new Error(value?.error || "Не удалось выполнить запрос.");
  return value;
}

function feedback(id, message = "", isError = false) {
  $(id).textContent = message;
  $(id).dataset.state = isError ? "error" : "";
}

function values() {
  const loader = $("loader").value;
  return {
    Name: $("name").value.trim(), Root: $("root").value.trim(), MC: $("mc").value,
    Loader: loader, Version: loader === "vanilla" ? "" : $("ver").value,
    Mods: loader === "fabric" && $("mods").checked, JavaPath: $("javaPath").value.trim()
  };
}

function controls() {
  const r = values();
  const locked = !ready || busy || sending || closed || scanning;
  $("fields").disabled = locked;
  $("playFields").disabled = locked;
  $("quit").disabled = busy || sending || closed;
  $("refresh").disabled = locked || refreshing;
  $("catalog").disabled = catalogLoading;
  $("ver").disabled = versionsLoading || r.Loader === "vanilla";
  $("start").disabled = locked || catalogLoading || versionsLoading ||
    !r.Name || !r.Root || !r.MC || (r.Loader !== "vanilla" && !r.Version);
  $("action").textContent = instances.some(i => i.Name === r.Name) ? "Проверить и дозагрузить" : "Установить сборку";
  for (const button of $("instances").querySelectorAll("button")) {
    button.disabled = locked || libraryRoot !== r.Root || button.dataset.invalid === "true";
  }
}

function options(element, ids, preferred) {
  element.replaceChildren(...ids.map(id => new Option(id, id)));
  if (ids.includes(preferred)) element.value = preferred;
}

async function versions(preferred) {
  const id = ++versionRequest;
  const {MC, Loader} = values();
  const vanilla = Loader === "vanilla";
  $("versionRow").hidden = vanilla;
  $("modsRow").hidden = Loader !== "fabric";
  $("mods").disabled = Loader !== "fabric";
  feedback("loaderMessage");
  versionsLoading = !vanilla;
  $("ver").replaceChildren(new Option(vanilla ? "Без загрузчика" : "Получаем версии…", ""));
  controls();
  if (vanilla) return;
  const sample = MC === "1.21.1" ? {fabric: "0.16.10", quilt: "0.30.0", forge: "52.1.21", neoforge: "21.1.268"}[Loader] : "";
  try {
    const ids = await api("/loaders?" + new URLSearchParams({mc: MC, loader: Loader}));
    if (id !== versionRequest) return;
    if (preferred && !ids.includes(preferred)) {
      options($("ver"), [preferred, ...ids], preferred);
      feedback("loaderMessage", "Сохранённой версии нет в текущем каталоге. При установке проверим её профиль.", true);
    } else {
      options($("ver"), ids, preferred || sample);
    }
  } catch (e) {
    if (id !== versionRequest) return;
    const fallback = preferred || sample;
    $("ver").replaceChildren(new Option(fallback || "Версии недоступны", fallback));
    feedback("loaderMessage", e.message + (fallback ? " Оставлена версия " + fallback + "." : " Обновите каталог или выберите другую версию игры."), true);
  } finally {
    if (id === versionRequest) {
      versionsLoading = false;
      controls();
    }
  }
}

async function catalog() {
  catalogLoading = true;
  feedback("catalogMessage", "Получаем список версий Minecraft…");
  controls();
  try {
    const ids = await api("/catalog");
    const mc = $("mc").value;
    if (mc && !ids.includes(mc)) ids.unshift(mc);
    options($("mc"), ids, mc);
    feedback("catalogMessage", "Каталог обновлён. Версий игры — " + ids.length + ".");
  } catch (e) {
    feedback("catalogMessage", e.message + " Текущий список сохранён.", true);
  } finally {
    catalogLoading = false;
    controls();
  }
}

function choose(item) {
  if (busy || sending) return;
  feedback("error");
  $("name").value = item.Name;
  if (![...$("mc").options].some(o => o.value === item.MC)) $("mc").add(new Option(item.MC, item.MC));
  $("mc").value = item.MC;
  $("loader").value = item.Loader;
  $("mods").checked = item.Mods;
  versions(item.Version);
  $("name").focus();
}

function showLibrary(items) {
  instances = items;
  $("instances").replaceChildren();
  if (!items.length) {
    const empty = document.createElement("div");
    empty.className = "empty";
    empty.innerHTML = '<svg aria-hidden="true"><use href="#folder-icon"/></svg><span>В этой папке пока нет сборок.<br>После установки они появятся здесь.</span>';
    $("instances").append(empty);
    return;
  }
  for (const item of items) {
    const row = document.createElement("button");
    row.className = "instance";
    row.type = "button";
    row.dataset.invalid = String(item.Status === "unreadable" || !Object.hasOwn(loaders, item.Loader));
    row.title = "Выбрать параметры сборки";
    const text = document.createElement("span");
    const name = document.createElement("strong");
    name.textContent = item.Name;
    const description = document.createElement("small");
    description.textContent = item.MC ? ["Minecraft " + item.MC, [loaders[item.Loader] || item.Loader, item.Version].join(" ").trim()].join(" · ") : "";
    text.append(name, description);
    const state = document.createElement("span");
    state.dataset.state = item.Status;
    state.textContent = labels[item.Status] || "Неизвестно";
    text.append(state);
    row.append(text);
    row.onclick = () => choose(item);
    const entry = document.createElement("div");
    entry.className = "entry";
    entry.append(row);
    if (item.Status === "installed" && row.dataset.invalid !== "true") {
      const actions = document.createElement("div");
      actions.className = "game-actions";
      const play = document.createElement("button");
      play.className = "play";
      play.innerHTML = '<svg aria-hidden="true"><use href="#play-icon"/></svg>Играть';
      play.setAttribute("aria-label", "Играть · " + item.Name);
      play.onclick = () => runGame(item, false);
      const check = document.createElement("button");
      check.className = "text-button";
      check.textContent = "Проверить";
      check.title = "Подготовить сборку без запуска игры";
      check.setAttribute("aria-label", "Проверить · " + item.Name);
      check.onclick = () => runGame(item, true);
      actions.append(play, check);
      entry.append(actions);
    }
    $("instances").append(entry);
  }
}

async function refresh() {
  const id = ++libraryRequest;
  const {Root} = values();
  refreshing = true;
  instances = [];
  $("instances").textContent = "Ищем сборки…";
  controls();
  try {
    if (!Root) throw new Error("Укажите полностью путь к папке данных.");
    const items = await api("/instances", {Root});
    if (id === libraryRequest) {
      libraryRoot = Root;
      showLibrary(items);
    }
  } catch (e) {
    if (id === libraryRequest) $("instances").textContent = e.message;
  } finally {
    if (id === libraryRequest) {
      refreshing = false;
      controls();
    }
  }
}

function display(s) {
  const p = s.Overall;
  const previouslyBusy = busy;
  busy = s.Busy;
  running = Boolean(s.PID);
  const launch = s.Action === "play" || s.Action === "check";
  $("jobTitle").textContent = {install: "Установка", check: "Проверка", play: "Игра"}[s.Action] || "Состояние";
  $("cancel").hidden = !busy;
  $("cancel").textContent = running ? "Остановить игру" : "Отменить";
  $("cancel").disabled = s.Canceling;
  $("status").dataset.state = s.Result;
  let state = busy ? (s.Canceling ? "Останавливаем…" : phases[p.Phase] || "Подготовка…") : results[s.Result] || "Ожидание";
  if (s.Outcome?.Started) state += " · Код " + s.Outcome.ExitCode;
  $("status").textContent = state;
  const complete = ["installed", "ready", "exited"].includes(s.Result);
  const preparing = !p.Phase || !["downloading", "java-downloading", "installing", "java-installing"].includes(p.Phase);
  const showBar = !running && (busy || (s.Action === "install" && complete));
  for (const id of ["progress", "percent", "counts"]) $(id).hidden = !showBar;
  const pending = busy && (preparing || p.Unknown);
  const fraction = p.Total > 0 ? Math.min(1, p.Received / p.Total) : 0;
  const percent = complete ? 100 : Math.min(99, Math.floor(fraction * 100));
  if (pending) $("progress").removeAttribute("value");
  else $("progress").value = percent;
  $("percent").textContent = pending ? "…" : percent + "%";
  $("files").textContent = numbers.format(p.Done) + " / " + numbers.format(p.Count);
  $("cached").textContent = numbers.format(p.Cached);
  let detail = "Установите сборку или выберите готовую.";
  if (launch && s.Game) {
    let tag = loaders[s.Game.Loader] + " " + s.Game.Version;
    if (s.LoaderConfirmed) tag += " активен";
    detail = [s.Request.Name, tag.trim(), "Java " + s.Game.Java, s.Game.MemoryMiB + " МиБ"].join(" · ");
    if (running) detail += " · PID " + s.PID;
    if (s.Outcome?.CrashReport) detail += " · " + s.Outcome.CrashReport;
  } else if (preparing && s.Request.Name) detail = s.Request.Name;
  else if (complete && p.Total === 0) detail = "Все файлы уже в кэше";
  else if (!preparing) detail = mib.format(p.Received / 1048576) + " / " +
    (p.Unknown ? "?" : mib.format(p.Total / 1048576)) + " МиБ" + (p.Unknown ? " · Уточняем размер" : "");
  $("detail").textContent = detail;
  $("path").textContent = busy ? p.Path : "";
  $("path").title = $("path").textContent;
  feedback("diagnostic", s.Error, Boolean(s.Error));
  const log = $("log");
  const follow = log.scrollTop + log.clientHeight >= log.scrollHeight - 24;
  const body = s.Log?.length ? s.Log.join("\n") : "Здесь появятся сообщения лаунчера и игры.";
  if (log.textContent !== body) {
    log.textContent = body;
    if (follow) log.scrollTop = log.scrollHeight;
  }
  if (s.Result === "error") $("journal").open = true;
  controls();
  if (previouslyBusy && !busy) refresh();
}

function memoryLimit(memory) {
  $("memory").max = memory.Max;
  $("memoryHint").textContent = "Доступно до " + numbers.format(memory.Max) + " МиБ";
}

$("javaPath").oninput = () => {
  $("javaSummary").textContent = $("javaPath").value.trim() ? "Java · Свой путь" : "Java · Автоматически";
};
$("findJava").onclick = async () => {
  scanning = true;
  controls();
  feedback("javaMessage", "Проверяем установленные версии Java…");
  $("javaList").hidden = true;
  try {
    const data = await api("/java", {});
    memoryLimit(data.Memory);
    const list = data.Runtimes || [];
    if (list.length) {
      $("javaList").replaceChildren(new Option("Выбрать Java…", ""), ...list.map(j => new Option(j.Version + " · " + j.Arch + " · " + j.Path, j.Path)));
      $("javaList").hidden = false;
      feedback("javaMessage", "Найдено версий Java — " + list.length + ".");
    } else feedback("javaMessage", "Системная Java не найдена. При запуске лаунчер проверит кэш и при необходимости загрузит Java.");
  } catch (e) {
    feedback("javaMessage", e.message, true);
  } finally {
    scanning = false;
    controls();
  }
};
$("javaList").onchange = () => {
  $("javaPath").value = $("javaList").value;
  $("javaPath").oninput();
};

async function runGame(item, check) {
  if (busy || sending || scanning || libraryRoot !== values().Root) return;
  feedback("playError");
  if (!$("nickname").checkValidity()) {
    feedback("playError", "Введите от 3 до 16 латинских букв, цифр или знаков подчёркивания.", true);
    $("nickname").focus();
    return;
  }
  if (!$("memory").checkValidity()) {
    feedback("playError", "Укажите объём памяти от 1 024 до " + numbers.format($("memory").max) + " МиБ.", true);
    $("memory").focus();
    return;
  }
  sending = true;
  controls();
  try {
    const {Root, JavaPath} = values();
    display(await api(check ? "/check" : "/play", {
      Root, Name: item.Name, JavaPath, Nickname: $("nickname").value, MemoryMiB: $("memory").valueAsNumber
    }));
    if (busy) schedule();
    $("jobTitle").scrollIntoView({block: "nearest"});
  } catch (e) {
    feedback("playError", e.message, true);
    await poll();
  } finally {
    sending = false;
    controls();
  }
}

function schedule(delay = 450) {
  clearTimeout(pollTimer);
  if (!closed) pollTimer = setTimeout(poll, delay);
}

async function poll() {
  try {
    const status = await api("/status");
    if (closed) return;
    display(status);
    if (busy) schedule();
  } catch (e) {
    if (closed) return;
    $("status").textContent = e.message;
    schedule(2500);
  }
}

$("settings").onsubmit = async event => {
  event.preventDefault();
  if ($("start").disabled || busy || sending) return;
  sending = true;
  feedback("error");
  controls();
  try {
    const status = await api("/install", values());
    display(status);
    if (busy) schedule();
    else await refresh();
    if (matchMedia("(max-width: 880px)").matches) $("status").scrollIntoView({block: "center"});
  } catch (e) {
    feedback("error", e.message, true);
    await poll();
  } finally {
    sending = false;
    controls();
  }
};

$("cancel").onclick = async () => {
  if (running && !confirm("Остановить Minecraft? Сначала сохраните мир. Если игра не ответит за 15 секунд, процесс завершится принудительно.")) return;
  $("cancel").disabled = true;
  try {
    display(await api(running ? "/stop" : "/cancel", {}));
  } catch (e) {
    feedback("error", e.message, true);
  }
  schedule(0);
};

$("quit").onclick = async () => {
  $("quit").disabled = true;
  try {
    await api("/quit", {});
    closed = true;
    clearTimeout(pollTimer);
    $("app").hidden = $("quit").hidden = true;
    $("closed").hidden = false;
  } catch (e) {
    feedback("error", e.message, true);
    controls();
  }
};

$("catalog").onclick = async () => {
  await catalog();
  await versions($("ver").value);
};
$("mc").onchange = () => versions();
$("loader").onchange = () => versions();
$("ver").onchange = controls;
$("refresh").onclick = refresh;
$("root").onchange = refresh;
$("root").oninput = $("name").oninput = controls;

async function init() {
  try {
    const [settings, status] = await Promise.all([api("/settings"), api("/status")]);
    $("build").textContent = "v" + settings.Version;
    $("build").title = settings.Version;
    $("root").value = status.Request.Root || settings.Root;
    memoryLimit(settings.Memory);
    $("memory").value = settings.Memory.Default;
    if (status.Request.Name) choose(status.Request);
    else versions();
    ready = true;
    display(status);
    if (busy) schedule();
    catalog();
    refresh();
  } catch (e) {
    feedback("error", e.message, true);
  }
}
init();
