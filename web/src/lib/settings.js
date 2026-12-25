// Saving a part of the settings: what changed goes on top of what is in force
// now, so two pages (or two browsers) do not undo each other's changes. One at
// a time: what is in force is known only when the save before has ended.
import { api } from './api.js';

let last = Promise.resolve();

export function putSettings(changes) {
  const save = last.then(async () => {
    const next = { ...(await api.get('/api/settings', 20_000)), ...changes };
    await api.put('/api/settings', next, 300_000);
    return next;
  });
  last = save.catch(() => {}); // one that failed does not hold up the next
  return save;
}
