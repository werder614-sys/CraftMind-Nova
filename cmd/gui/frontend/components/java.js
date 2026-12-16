import {message} from "../bridge.js";
import {$, numbers, feedback} from "../view.js";

export function memoryLimit(memory) {
  $("memory").max = memory.Max;
  $("memoryHint").textContent = "Доступно до " + numbers.format(memory.Max) + " МиБ";
}

export function setupJava(api, store) {
  $("javaPath").oninput = () => {
    $("javaSummary").textContent = $("javaPath").value.trim() ? "Java · Свой путь" : "Java · Автоматически";
  };
  $("findJava").onclick = async () => {
    store.update({scanning: true});
    feedback("javaMessage", "Проверяем установленные версии Java…");
    $("javaList").hidden = true;
    try {
      const data = await api.discoverJava();
      memoryLimit(data.Memory);
      const list = data.Runtimes || [];
      if (list.length) {
        $("javaList").replaceChildren(new Option("Выбрать Java…", ""), ...list.map(j => new Option(j.Version + " · " + j.Arch + " · " + j.Path, j.Path)));
        $("javaList").hidden = false;
        feedback("javaMessage", "Найдено версий Java — " + list.length + ".");
      } else feedback("javaMessage", "Системная Java не найдена. При запуске лаунчер проверит кэш и при необходимости загрузит Java.");
    } catch (e) {
      feedback("javaMessage", message(e), true);
    } finally {
      store.update({scanning: false});
    }
  };
  $("javaList").onchange = () => {
    $("javaPath").value = $("javaList").value;
    $("javaPath").oninput();
  };
}
