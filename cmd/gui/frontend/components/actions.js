import {message} from "../bridge.js";
import {locked, playerRequest} from "../store.js";
import {$, feedback, numbers, values} from "../view.js";

export function setupActions(api, store) {
  async function start(operation, errorField) {
    if (locked(store.state)) return;
    feedback(errorField);
    store.update({sending: true});
    try {
      store.receive(await operation());
      if (matchMedia("(max-width: 880px)").matches) $("status").scrollIntoView({block: "center"});
      else $("jobTitle").scrollIntoView({block: "nearest"});
    } catch (error) {
      feedback(errorField, message(error), true);
    } finally {
      store.update({sending: false});
    }
  }

  $("settings").onsubmit = event => {
    event.preventDefault();
    if (!$("start").disabled) return start(() => api.install(values()), "error");
  };

  $("cancel").onclick = async () => {
    const {job, interrupting} = store.state;
    if (!job?.Busy || interrupting || job.Canceling) return;
    store.update({interrupting: true});
    try {
      store.receive(await api.interrupt(job));
    } catch (error) {
      feedback("diagnostic", message(error), true);
    } finally {
      store.update({interrupting: false});
    }
  };

  return function runGame(item, check) {
    if (locked(store.state) || store.state.libraryRoot !== values().Root) return;
    const identity = playerRequest(store.state, $("nickname").value);
    if (!identity) {
      feedback("playError", "Войдите в аккаунт и обновите сведения о лицензии.", true);
      return;
    }
    if (!identity.AccountID && !$("nickname").checkValidity()) {
      feedback("playError", "Введите от 3 до 16 латинских букв, цифр или знаков подчёркивания.", true);
      $("nickname").focus();
      return;
    }
    if (!$("memory").checkValidity()) {
      feedback("playError", "Укажите объём памяти от 1 024 до " + numbers.format($("memory").max) + " МиБ.", true);
      $("memory").focus();
      return;
    }
    const {Root, JavaPath} = values();
    const request = {
      Root, Name: item.Name, JavaPath, ...identity, MemoryMiB: $("memory").valueAsNumber
    };
    return start(() => check ? api.check(request) : api.play(request), "playError");
  };
}
