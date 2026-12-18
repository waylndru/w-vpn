// One status poll for the whole app: the route in the background, the
// sidebar and the servers page all read it, and the speed chart keeps
// filling while another page is open.
import { api } from './api.js';
import { addSample, clearSamples } from './speedHistory.svelte.js';

export const live = $state({ status: null });

export async function refreshStatus() {
  try {
    const st = await api.get('/api/status');
    live.status = st;
    if (st.xray?.running) {
      addSample(st.traffic?.total?.downRate, st.traffic?.total?.upRate);
    } else {
      clearSamples();
    }
  } catch {}
}

let timer = 0;
export function startStatus() {
  if (timer) return;
  refreshStatus();
  timer = setInterval(refreshStatus, 2000);
}

export function stopStatus() {
  clearInterval(timer);
  timer = 0;
  live.status = null;
}
