import {$, numbers, loaders, feedback} from "../view.js";

const mib = new Intl.NumberFormat("ru-RU", {minimumFractionDigits: 2, maximumFractionDigits: 2});
const phases = {
  account: "Проверяем лицензию и профиль…",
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

export function display(s) {
  const p = s.Overall;
  const busy = s.Busy;
  const running = Boolean(s.PID);
  const launch = s.Action === "play" || s.Action === "check";
  $("jobTitle").textContent = {install: "Установка", check: "Проверка", play: "Игра"}[s.Action] || "Состояние";
  $("cancel").hidden = !busy;
  $("cancel").textContent = running ? "Остановить игру" : "Отменить";
  $("status").dataset.state = s.Result;
  let state = busy ? (s.Canceling ? "Останавливаем…" : phases[p.Phase] || "Подготовка…") : results[s.Result] || "Ожидание";
  if (busy && !s.Canceling && p.Retry) state += " · Попытка " + p.Retry + " через " + Math.ceil(p.WaitMS/1000) + " с";
  if (busy && !s.Canceling && p.Resumed) state += " · Продолжаем с " + mib.format(p.Resumed / 1048576) + " МиБ";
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
}
