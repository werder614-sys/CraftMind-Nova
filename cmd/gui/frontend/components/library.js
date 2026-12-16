import {message} from "../bridge.js";
import {$, controls, loaders, values} from "../view.js";

const labels = {
  installed: "Установлена", installing: "Не завершена", error: "Ошибка",
  canceled: "Отменена", unreadable: "Ошибка чтения"
};

function showLibrary(items, choose, runGame) {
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

export function setupLibrary(api, store, choose, runGame) {
  async function refresh() {
    const current = store.query("library");
    const {Root} = values();
    $("instances").textContent = "Ищем сборки…";
    store.update({refreshing: true, instances: [], libraryRoot: ""});
    try {
      if (!Root) throw new Error("Укажите полностью путь к папке данных.");
      const items = await api.instances(Root);
      if (!current()) return;
      showLibrary(items, choose, runGame);
      store.update({instances: items, libraryRoot: Root});
    } catch (error) {
      if (current()) $("instances").textContent = message(error);
    } finally {
      if (current()) store.update({refreshing: false});
    }
  }

  $("refresh").onclick = refresh;
  $("root").onchange = refresh;
  $("root").oninput = $("name").oninput = () => controls(store.state);
  return refresh;
}
