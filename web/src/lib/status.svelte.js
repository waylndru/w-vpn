// One status poll for the whole app: the servers page and the speed chart
// read it, and the chart keeps filling while another page is open.
//
// live.running is what the UI shows, steadier than Xray itself: switching
// servers restarts Xray for half a second, and showing that as a disconnect
// collapses and re-opens the whole status card. So a restart the user asked
// for (up to 4 s), or a drop seen for under 1.5 s, still reads as running.
//
// live.silent: the router has not answered for 5 s, as in the Windows app.
import { api } from './api.js';
import { addSample, clearSamples, replaceSamples } from './speedHistory.svelte.js';

const SWITCH_MS = 4000;
const GRACE_MS = 1500;
const POLL_MS = 2000;
const SILENT_MS = 5000;

export const live = $state({ status: null, running: false, silent: false });

let switchingUntil = 0;
let downSince = 0;
let askedSince = 0; // the first question since the last answer

export async function refreshStatus() {
  askedSince ||= Date.now();
  try {
    const st = await api.get('/api/status', 8000);
    const now = Date.now();
    const back = live.silent;
    askedSince = 0;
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
    live.silent = false;
    if (up) {
      addSample(st.traffic?.total?.downRate, st.traffic?.total?.upRate);
    } else if (!shown) {
      clearSamples();
    }
    if (back) loadHistory(); // the server knows what is missing here
  } catch {}
}

let ticked = 0;
function tick() {
  const now = Date.now();
  // hidden or asleep nothing was asked, so silence means nothing
  if (document.hidden || now - ticked > SILENT_MS) askedSince = 0;
  ticked = now;
  if (document.hidden) return; // onVisible catches up, the server keeps the history
  if (askedSince && now - askedSince > SILENT_MS) {
    live.silent = true;
    live.running = false;
    downSince = 0;
    clearSamples();
  }
  refreshStatus();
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
  if (document.hidden) return;
  askedSince = 0;
  refreshStatus().then(loadHistory);
}

let timer = 0;
export function startStatus() {
  if (timer) return;
  askedSince = 0;
  ticked = Date.now();
  refreshStatus().then(loadHistory);
  timer = setInterval(tick, POLL_MS);
  document.addEventListener('visibilitychange', onVisible);
}

export function stopStatus() {
  clearInterval(timer);
  timer = 0;
  document.removeEventListener('visibilitychange', onVisible);
  live.status = null;
  live.running = false;
  live.silent = false;
}
