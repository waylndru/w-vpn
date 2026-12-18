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

// Puts the server's own record in place of what this page collected: the
// server samples every 2 s whatever the page does, while a page in a
// background tab is polled about once a minute. `now` is the server's clock
// at the time of the answer, so the samples land right on this one.
export function replaceSamples(samples, now) {
  const shift = Date.now() - now;
  speedHistory.samples = samples.map((x) => ({ t: x.t + shift, down: x.down || 0, up: x.up || 0 }));
}
