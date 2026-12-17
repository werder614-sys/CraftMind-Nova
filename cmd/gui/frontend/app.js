import {desktop, message} from "./bridge.js";
import {createStore} from "./store.js";
import {$, controls, feedback} from "./view.js";
import {setupActions} from "./components/actions.js";
import {setupCatalog} from "./components/catalog.js";
import {setupJava, memoryLimit} from "./components/java.js";
import {setupLibrary} from "./components/library.js";
import {setupBrowse} from "./components/browse.js";
import {display} from "./components/progress.js";
import {setupAccounts} from "./components/accounts.js";

async function init() {
  const api = desktop();
  const store = createStore();
  const catalog = setupCatalog(api, store);
  const actions = setupActions(api, store, name => refresh(name));
  const refresh = setupLibrary(api, store, catalog.choose, actions);
  setupJava(api, store);
  setupAccounts(api, store);
  setupBrowse(api, store, actions);
  for (const button of document.querySelectorAll(".close")) button.onclick = () => button.closest("dialog").close();
  let original;
  $("preferences").onclick = () => {
    original = ["root","memory","javaPath"].map(id => [id,$(id).value]);
    $("preferencesDialog").showModal();
  };
  $("preferencesDialog").onclose = () => {
    if (original) {
      for (const [id,value] of original) $(id).value = value;
      $("javaPath").oninput();
    }
    controls(store.state);
  };
  $("saveSettings").onclick = async () => {
    if (!$("root").reportValidity() || !$("memory").reportValidity()) return;
    const root = $("root").value.trim();
    try { await api.instances(root); }
    catch (e) { feedback("javaMessage", message(e), true); $("javaMessage").closest("details").open = true; return; }
    if (!$("preferencesDialog").open) return;
    original = null;
    $("preferencesDialog").close();
    await refresh();
  };
  function expand(open) {
    $("panel").hidden = !open;
    $("expand").setAttribute("aria-expanded",String(open));
  }
  $("expand").onclick = () => expand($("panel").hidden);
  store.subscribe((state, previous) => {
    const job = state.job;
    controls(state);
    if (!job || job === previous.job) return;
    display(job);
    if (job.Result === "error") expand(true);
    if (state.ready && job.Result && !job.Busy) refresh(job.Action === "install" ? job.Request.Name : "");
  });

  window.addEventListener("pagehide", api.onStatus(store.receive), {once:true});
  window.addEventListener("pagehide", api.onAccounts(store.receiveAccounts), {once:true});
  const {Settings: settings, Status: snapshot, Accounts: accounts} = await api.initial();
  if (settings.CurseForge) {
    $("curseforge").disabled = false;
    $("curseforge").textContent = "CurseForge";
  }
  store.receiveAccounts(accounts);
  store.receive(snapshot);
  const job = store.state.job;
  $("root").value = job.Request.Root || settings.Root;
  memoryLimit(settings.Memory);
  $("memory").value = settings.Memory.Default;
  store.update({ready:true});
  catalog.versions();
  catalog.refresh();
  refresh();
}
init().catch(error => feedback("libraryMessage", message(error), true));
