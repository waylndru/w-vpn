<script>
  import { speedHistory, WINDOW_MS } from '../lib/speedHistory.svelte.js';
  import { speed } from '../lib/format.js';
  import { Tween } from 'svelte/motion';
  import { T, ease, ms } from '../lib/motion.js';
  import { tr } from '../lib/i18n.svelte.js';

  const W = 600;
  const H = 120;
  const GAP_MS = 7000; // samples further apart than this were not polled: draw a break
  // The chart shows the past with a delay a little longer than the 2 s poll,
  // so each new sample is already drawn just past the right edge and slides
  // in, instead of the line growing in jumps.
  const LAG_MS = 2500;

  // Paths are drawn once per sample, in a time frame fixed at mount; the
  // window glides over them by a transform, every frame while the page is
  // visible. Only the transform changes per frame, not the paths.
  const T0 = Date.now();
  let view = $state(Date.now() - LAG_MS); // the time at the right edge
  let hover = $state(null); // index into samples

  $effect(() => {
    let raf = 0;
    let timer = 0;
    const smooth = ms(1) > 0;
    const frame = () => {
      view = Date.now() - LAG_MS;
      raf = requestAnimationFrame(frame);
    };
    const start = () => {
      stop();
      if (document.hidden) return;
      if (smooth) raf = requestAnimationFrame(frame);
      else timer = setInterval(() => (view = Date.now() - LAG_MS), 1000);
    };
    const stop = () => {
      cancelAnimationFrame(raf);
      clearInterval(timer);
    };
    start();
    document.addEventListener('visibilitychange', start);
    return () => {
      stop();
      document.removeEventListener('visibilitychange', start);
    };
  });

  const samples = $derived(speedHistory.samples);

  // at least 1 Mbit/s, so silence looks like silence
  const top = $derived(Math.max(125_000, 1.1 * Math.max(0, ...samples.map((s) => Math.max(s.down, s.up)))));
  // when the scale changes, the line stretches to it instead of jumping
  const scale = Tween.of(() => top, { duration: ms(T.slow), easing: ease });

  const x = (t) => ((t - T0) / WINDOW_MS) * W;
  const y = (v) => H - (v / scale.current) * (H - 4);
  const offset = $derived(W - x(view));

  function segments(key) {
    const out = [];
    let cur = [];
    for (let i = 0; i < samples.length; i++) {
      if (i && samples[i].t - samples[i - 1].t > GAP_MS) {
        if (cur.length) out.push(cur);
        cur = [];
      }
      cur.push(samples[i]);
    }
    if (cur.length) out.push(cur);
    return out.map((seg) => {
      const line = seg.map((s, i) => `${i ? 'L' : 'M'}${x(s.t).toFixed(1)},${y(s[key]).toFixed(1)}`).join('');
      return { line, area: line + `L${x(seg[seg.length - 1].t).toFixed(1)},${H}L${x(seg[0].t).toFixed(1)},${H}Z` };
    });
  }

  const down = $derived(segments('down'));
  const up = $derived(segments('up'));

  function onMove(e) {
    if (!samples.length) return;
    const r = e.currentTarget.getBoundingClientRect();
    const t = view - WINDOW_MS + ((e.clientX - r.left) / r.width) * WINDOW_MS;
    let best = 0;
    for (let i = 1; i < samples.length; i++) {
      if (Math.abs(samples[i].t - t) < Math.abs(samples[best].t - t)) best = i;
    }
    hover = best;
  }

  const h = $derived(hover !== null ? samples[hover] : null);
  const hoverPct = $derived(h ? Math.min(100, Math.max(0, ((h.t - (view - WINDOW_MS)) / WINDOW_MS) * 100)) : 0);
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="speed-chart" onpointermove={onMove} onpointerleave={() => (hover = null)}>
  <svg viewBox="0 0 {W} {H}" preserveAspectRatio="none" aria-hidden="true">
    <g transform="translate({offset.toFixed(2)} 0)">
      {#each down as s}
        <path class="area down" d={s.area} />
        <path class="line down" d={s.line} vector-effect="non-scaling-stroke" />
      {/each}
      {#each up as s}
        <path class="line up" d={s.line} vector-effect="non-scaling-stroke" />
      {/each}
    </g>
  </svg>
  {#if h}
    <span class="cursor" style="left:{hoverPct}%"></span>
    <span class="readout small">↓ {speed(h.down)} · ↑ {speed(h.up)} · {Math.max(0, Math.round((Date.now() - h.t) / 1000))} {tr('s ago', 'с назад')}</span>
  {/if}
</div>

<style>
  .speed-chart { position: relative; height: 54px; min-width: 0; cursor: crosshair; touch-action: pan-y; }
  /* clipped: new samples wait just past the right edge before they slide in */
  svg { display: block; width: 100%; height: 100%; overflow: hidden; }
  .area.down { fill: var(--accent); opacity: 0.22; }
  .line { fill: none; stroke-width: 1.6; stroke-linejoin: round; stroke-linecap: round; }
  .line.down { stroke: var(--accent); }
  .line.up { stroke: var(--series-up); stroke-width: 1.4; }
  .cursor { position: absolute; top: 0; bottom: 0; width: 1px; background: var(--muted); pointer-events: none; }
  .readout { position: absolute; right: 0; bottom: calc(100% + 4px); white-space: nowrap; color: var(--muted); font-variant-numeric: tabular-nums; pointer-events: none; }
</style>
