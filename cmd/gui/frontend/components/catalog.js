import {message} from "../bridge.js";
import {locked} from "../store.js";
import {$, feedback, controls, values} from "../view.js";

function options(element, ids, preferred) {
  element.replaceChildren(...ids.map(id => new Option(id, id)));
  if (ids.includes(preferred)) element.value = preferred;
}

export function setupCatalog(api, store) {
  async function versions(preferred) {
    const current = store.query("versions");
    const {MC, Loader} = values();
    const vanilla = Loader === "vanilla";
    $("versionRow").hidden = vanilla;
    $("modsRow").hidden = Loader !== "fabric";
    $("mods").disabled = Loader !== "fabric";
    feedback("loaderMessage");
    $("ver").replaceChildren(new Option(vanilla ? "Без загрузчика" : "Получаем версии…", ""));
    store.update({versionsLoading: !vanilla});
    if (vanilla) return;
    const sample = MC === "1.21.1" ? {fabric: "0.16.10", quilt: "0.30.0", forge: "52.1.21", neoforge: "21.1.268"}[Loader] : "";
    try {
      const ids = await api.loaders(MC, Loader);
      if (!current()) return;
      if (preferred && !ids.includes(preferred)) {
        options($("ver"), [preferred, ...ids], preferred);
        feedback("loaderMessage", "Сохранённой версии нет в текущем каталоге. При установке проверим её профиль.", true);
      } else {
        options($("ver"), ids, preferred || sample);
      }
    } catch (e) {
      if (!current()) return;
      const fallback = preferred || sample;
      $("ver").replaceChildren(new Option(fallback || "Версии недоступны", fallback));
      feedback("loaderMessage", message(e) + (fallback ? " Оставлена версия " + fallback + "." : " Обновите каталог или выберите другую версию игры."), true);
    } finally {
      if (current()) store.update({versionsLoading: false});
    }
  }

  async function refresh() {
    store.update({catalogLoading: true});
    feedback("catalogMessage", "Получаем список версий Minecraft…");
    try {
      const ids = await api.catalog();
      const mc = $("mc").value;
      if (mc && !ids.includes(mc)) ids.unshift(mc);
      options($("mc"), ids, mc);
      const filter = $("gameFilter");
      const value = filter.value;
      filter.replaceChildren(new Option("Все версии", ""), ...ids.map(id => new Option(id, id)));
      filter.value = value;
      feedback("catalogMessage", "Каталог обновлён. Версий игры — " + ids.length + ".");
    } catch (e) {
      feedback("catalogMessage", message(e) + " Текущий список сохранён.", true);
    } finally {
      store.update({catalogLoading: false});
    }
  }

  function choose(item) {
    if (locked(store.state)) return;
    feedback("error");
    $("name").value = item.Name;
    if (![...$("mc").options].some(o => o.value === item.MC)) $("mc").add(new Option(item.MC, item.MC));
    $("mc").value = item.MC;
    $("loader").value = item.Loader;
    $("mods").checked = item.Mods;
    versions(item.Version);
    $("name").focus();
  }

  $("catalog").onclick = async () => {
    await refresh();
    await versions($("ver").value);
  };
  $("mc").onchange = () => versions();
  $("loader").onchange = () => versions();
  $("ver").onchange = () => controls(store.state);
  return {refresh, versions, choose};
}
