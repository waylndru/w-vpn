// One status poll for the whole app: the servers page and the speed chart
// read it, and the chart keeps filling while another page is open.
//
// live.running is what the UI shows, steadier than Xray itself: switching
// servers restarts Xray for half a second, and showing that as a disconnect
// collapses and re-opens the whole status card. So a restart the user asked
// for (up to 4 s), or a drop seen for under 1.5 s, still reads as running.
import { api } from './api.js';
import { addSample, clearSamples, replaceSamples } from './speedHistory.svelte.js';

const SWITCH_MS = 4000;
const GRACE_MS = 1500;

export const live = $state({ status: null, running: false });

let switchingUntil = 0;
let downSince = 0;

export async function refreshStatus() {
  try {
    const st = await api.get('/api/status');
    const now = Date.now();
    const up = !!(st.enabled && st.xray?.running);
    let shown = up;
    if (up) {
      downSince = 0;
      switchingUntil = 0;
    } else if (st.enabled && live.running) {
      if (!downSince) downSince = now;
      shown = now < switchingUntil || now - downSince < GRACE_MS;
    }
    live.status = st;
    live.running = shown;
    if (up) {
      addSample(st.traffic?.total?.downRate, st.traffic?.total?.upRate);
    } else if (!shown) {
      clearSamples();
    }
  } catch {}
}

// Called when the user picks another server: hold the "running" look while
// Xray restarts, and poll faster so the new state shows as soon as it is up.
export function markSwitching() {
  switchingUntil = Date.now() + SWITCH_MS;
  for (const t of [500, 1000, 1600, 2400, 3300]) setTimeout(refreshStatus, t);
}

// The speed chart's last 5 minutes from the server, whole: on start and on
// coming back to the tab, when what the page gathered itself has holes.
async function loadHistory() {
  try {
    const h = await api.get('/api/traffic/history');
    if (live.running) replaceSamples(h.samples || [], h.now);
  } catch {}
}

function onVisible() {
  if (!document.hidden) refreshStatus().then(loadHistory);
}

let timer = 0;
export function startStatus() {
  if (timer) return;
  refreshStatus().then(loadHistory);
  // a hidden tab asks nothing: onVisible catches up, the server keeps the history
  timer = setInterval(() => document.hidden || refreshStatus(), 2000);
  document.addEventListener('visibilitychange', onVisible);
}

export function stopStatus() {
  clearInterval(timer);
  timer = 0;
  document.removeEventListener('visibilitychange', onVisible);
  live.status = null;
  live.running = false;
}
