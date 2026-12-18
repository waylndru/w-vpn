// Speed samples kept for the page's lifetime, so the chart survives switching
// pages. Each sample is {t: ms, down: bytes/s, up: bytes/s}.
export const WINDOW_MS = 5 * 60 * 1000;

export const speedHistory = $state({ samples: [] });

export function addSample(down, up) {
  const t = Date.now();
  const s = speedHistory.samples;
  s.push({ t, down: down || 0, up: up || 0 });
  while (s.length && s[0].t < t - WINDOW_MS) s.shift();
}

export function clearSamples() {
  speedHistory.samples.length = 0;
}
