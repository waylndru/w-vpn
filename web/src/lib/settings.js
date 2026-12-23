// Saving a part of the settings: what changed goes on top of what is in force
// now, so two pages (or two browsers) do not undo each other's changes.
import { api } from './api.js';

export async function putSettings(changes) {
  const next = { ...(await api.get('/api/settings')), ...changes };
  await api.put('/api/settings', next);
  return next;
}
