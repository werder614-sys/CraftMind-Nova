// The production Wails runtime injects these bindings into the main WebView.
// Keep toolkit access here so components can work with ordinary promises.
export function message(error) {
  const text = typeof error === "string" ? error : error?.message;
  return text || "Не удалось выполнить действие. Повторите попытку.";
}

export function desktop(host = window) {
  const app = host.go?.main?.App;
  const runtime = host.runtime;
  if (!app || !runtime) throw new Error("Не удалось подключиться к Wails. Перезапустите CRAFTMIND nova.");

  return {
    initial: () => app.Initial(),
    catalog: () => app.Catalog(),
    loaders: (mc, loader) => app.Loaders(mc, loader),
    external: url => runtime.BrowserOpenURL(url),
    details: (id,pin) => app.Details(id,pin),
    editions: id => app.Editions(id),
    notes: (id,v) => app.Notes(id,v),
    instances: root => app.Instances(root),
    createProject: (root, name) => app.CreateProject(root, name),
    wishlist: (root, name) => app.Wishlist(root, name),
    changeWishlist: (root, name, item, remove) => app.ChangeWishlist(root, name, item, remove),
    editWish: (root, name, item) => app.EditWish(root, name, item),
    target: (root,name) => app.Target(root,name),
    analyze: (root,name,t,edit,items) => app.Analyze(root,name,t,edit,items),
    onAnalysis: listener => runtime.EventsOn("nova:analysis",listener),
    rename: (root,name,label) => app.Rename(root,name,label),
    openInstance: (root,name) => app.OpenInstance(root,name),
    inspect: (root,name) => app.Inspect(root,name),
    cancelAnalysis: () => app.CancelAnalysis(),
    candidates: (plan,id,text,global) => app.Candidates(plan,id,text,global),
    search: query => app.Search(query),
    releases: (id, mc, loader) => app.PackVersions(id, mc, loader),
    installPack: request => app.InstallPack(request),
    installCollection: (id,name,java,target,external) => app.InstallCollection(id,name,java,target,external),
    discoverJava: () => app.DiscoverJava(),
    install: request => app.Install(request),
    check: request => app.Check(request),
    play: request => app.Play(request),
    interrupt: job => job.PID ? app.Stop(job.ID, job.PID) : app.Cancel(job.ID),
    onStatus: listener => runtime.EventsOn("nova:status", listener),
    onAccounts: listener => runtime.EventsOn("nova:accounts", listener),
    signIn: id => app.SignIn(id),
    selectAccount: id => app.SelectAccount(id),
    refreshAccount: id => app.RefreshAccount(id),
    signOut: id => app.SignOut(id),
    removeAccount: id => app.RemoveAccount(id),
    cancelAccount: id => app.CancelAccount(id),
    quit: () => runtime.Quit()
  };
}
