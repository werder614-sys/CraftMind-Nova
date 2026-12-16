import {desktop, message} from "./bridge.js";
import {createStore} from "./store.js";
import {$, controls, feedback} from "./view.js";
import {setupActions} from "./components/actions.js";
import {setupCatalog} from "./components/catalog.js";
import {setupJava, memoryLimit} from "./components/java.js";
import {setupLibrary} from "./components/library.js";
import {display} from "./components/progress.js";

async function init() {
  const api = desktop();
  const store = createStore();
  const runGame = setupActions(api, store);
  const catalog = setupCatalog(api, store);
  const refresh = setupLibrary(api, store, catalog.choose, runGame);
  setupJava(api, store);

  store.subscribe((state, previous) => {
    const job = state.job;
    controls(state);
    if (!job || job === previous.job) return;
    display(job);
    // A cached operation may complete before the first busy notification.
    if (state.ready && job.Result && !job.Busy) refresh();
  });

  const unsubscribe = api.onStatus(store.receive);
  window.addEventListener("pagehide", unsubscribe, {once: true});
  $("quit").onclick = () => {
    store.update({closing: true});
    api.quit();
  };

  const {Settings: settings, Status: snapshot} = await api.initial();
  if (store.state.closing) return;
  store.receive(snapshot);
  const job = store.state.job;
  $("build").textContent = "v" + settings.Version;
  $("build").title = settings.Version;
  $("root").value = job.Request.Root || settings.Root;
  memoryLimit(settings.Memory);
  $("memory").value = settings.Memory.Default;
  store.update({ready: true});
  if (job.Request.Name && !job.Busy) catalog.choose(job.Request);
  else catalog.versions();
  catalog.refresh();
  refresh();
}

init().catch(error => feedback("error", message(error), true));
