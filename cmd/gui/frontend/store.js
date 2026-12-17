// A binding can resolve after a newer event has arrived. Revisions come
// from Go and increase across jobs, including cancellation and completion.
export function createStore() {
  let state = Object.freeze({
    ready: false, closing: false, sending: false, interrupting: false,
    accounts: null, accountSending: false, confirmRemoval: "", accountError: "",
    scanning: false, refreshing: false, catalogLoading: false, versionsLoading: false,
    instances: [], libraryRoot: "", job: null, active: "", page: "library",
    wishes: [], loadingWishes: false, savingWish: false, results: [], searching: false,
    total: 0, offset: 0, kind: "mod", showWishes: false
  });
  const listeners = new Set();
  const queries = new Map();

  function update(patch) {
    if (state.closing) return;
    const previous = state;
    state = Object.freeze({...state, ...patch});
    for (const listener of listeners) listener(state, previous);
  }

  return {
    get state() { return state; },
    update,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    receive(job) {
      if (!job || job.Revision <= (state.job?.Revision ?? -1)) return;
      update({job});
    },
    receiveAccounts(accounts) {
      if (!accounts || accounts.Revision <= (state.accounts?.Revision ?? -1)) return;
      update({accounts, confirmRemoval: "", accountError: ""});
    },
    // Changing the loader or the data folder supersedes the older request.
    query(name) {
      const current = Symbol(name);
      queries.set(name, current);
      return () => !state.closing && queries.get(name) === current;
    }
  };
}

export function locked(state) {
  return !state.ready || state.closing || state.sending || state.scanning || state.accountSending ||
    Boolean(state.job?.Busy || state.accounts?.Busy);
}

export function selected(state) {
  const view = state.accounts?.View;
  return view?.Accounts?.find(item => item.Profile.UUID === view.Active);
}

export function playerRequest(state, nickname) {
  const id = state.accounts?.View?.Active || "";
  if (!id) return {AccountID: "", Nickname: nickname};
  const item = selected(state);
  if (!item?.SignedIn || item.License === "missing") return null;
  return {AccountID: id, Nickname: ""};
}
