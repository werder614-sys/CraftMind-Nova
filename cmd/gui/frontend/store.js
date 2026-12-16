// A binding can resolve after a newer event has arrived. Revisions come
// from Go and increase across jobs, including cancellation and completion.
export function createStore() {
  let state = Object.freeze({
    ready: false, closing: false, sending: false, interrupting: false,
    scanning: false, refreshing: false, catalogLoading: false, versionsLoading: false,
    instances: [], libraryRoot: "", job: null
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
    // Changing the loader or the data folder supersedes the older request.
    query(name) {
      const current = Symbol(name);
      queries.set(name, current);
      return () => !state.closing && queries.get(name) === current;
    }
  };
}

export function locked(state) {
  return !state.ready || state.closing || state.sending || state.scanning || Boolean(state.job?.Busy);
}
