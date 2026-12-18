// App-wide toast messages.
export const toasts = $state({ list: [] });
let next = 1;

export function toast(text, kind = 'info', ms = 4000) {
  const id = next++;
  toasts.list.push({ id, text, kind });
  setTimeout(() => {
    toasts.list = toasts.list.filter((t) => t.id !== id);
  }, ms);
}

export const ok = (t) => toast(t, 'ok');
export const fail = (e) => toast(e?.message || String(e), 'error', 7000);
