<script>
  import { speedHistory, WINDOW_MS } from '../lib/speedHistory.svelte.js';
  import { speed } from '../lib/format.js';

  const W = 600;
  const H = 120;
  const GAP_MS = 7000; // samples further apart than this were not polled: draw a break

  let now = $state(Date.now());
  let hover = $state(null); // index into samples

  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(t);
  });

  const samples = $derived(speedHistory.samples);

  // A round top for the scale in bits, so the gridline reads as a plain number.
  const top = $derived.by(() => {
    const peak = Math.max(0, ...samples.map((s) => Math.max(s.down, s.up))) * 8;
    if (peak <= 0) return 1e6 / 8;
    const p = 10 ** Math.floor(Math.log10(peak));
    const step = [1, 2, 5, 10].find((m) => m * p >= peak);
    return (step * p) / 8;
  });

  const x = (t) => ((t - (now - WINDOW_MS)) / WINDOW_MS) * W;
  const y = (v) => H - (v / top) * (H - 4);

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
    return out.map((seg) => ({
      line: seg.map((s, i) => `${i ? 'L' : 'M'}${x(s.t).toFixed(1)},${y(s[key]).toFixed(1)}`).join(''),
      area:
        seg.map((s, i) => `${i ? 'L' : 'M'}${x(s.t).toFixed(1)},${y(s[key]).toFixed(1)}`).join('') +
        `L${x(seg[seg.length - 1].t).toFixed(1)},${H}L${x(seg[0].t).toFixed(1)},${H}Z`,
    }));
  }

  const down = $derived(segments('down'));
  const up = $derived(segments('up'));

  function onMove(e) {
    if (!samples.length) return;
    const r = e.currentTarget.getBoundingClientRect();
    const t = now - WINDOW_MS + ((e.clientX - r.left) / r.width) * WINDOW_MS;
    let best = 0;
    for (let i = 1; i < samples.length; i++) {
      if (Math.abs(samples[i].t - t) < Math.abs(samples[best].t - t)) best = i;
    }
    hover = best;
  }

  const h = $derived(hover !== null ? samples[hover] : null);
  const hoverPct = $derived(h ? Math.min(100, Math.max(0, (x(h.t) / W) * 100)) : 0);
</script>

<div class="speed-chart">
  <div class="speed-legend small">
    <span class="key down">Download</span>
    <span class="key up">Upload</span>
    <span class="spacer"></span>
    {#if h}
      <span class="readout">{Math.round((now - h.t) / 1000)} s ago: down {speed(h.down)}, up {speed(h.up)}</span>
    {/if}
  </div>
  <div class="speed-frame">
    <span class="axis y-top">{speed(top)}</span>
    <span class="axis y-mid">{speed(top / 2)}</span>
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="speed-plot" onpointermove={onMove} onpointerleave={() => (hover = null)}>
      <svg viewBox="0 0 {W} {H}" preserveAspectRatio="none" aria-hidden="true">
        <line class="grid" x1="0" x2={W} y1="4" y2="4" vector-effect="non-scaling-stroke" />
        <line class="grid" x1="0" x2={W} y1={H / 2 + 2} y2={H / 2 + 2} vector-effect="non-scaling-stroke" />
        {#each down as s}
          <path class="area down" d={s.area} />
          <path class="line down" d={s.line} vector-effect="non-scaling-stroke" />
        {/each}
        {#each up as s}
          <path class="line up" d={s.line} vector-effect="non-scaling-stroke" />
        {/each}
      </svg>
      {#if h}<span class="cursor" style="left:{hoverPct}%"></span>{/if}
      {#if samples.length < 2}
        <div class="speed-empty muted small">Collecting samples…</div>
      {/if}
    </div>
    <div class="x-axis"><span>5 min ago</span><span>now</span></div>
  </div>
</div>

<style>
  .speed-chart { margin-top: var(--hero-pad, 20px); }
  .speed-legend { display: flex; align-items: center; gap: 14px; margin-bottom: 8px; height: 20px; }
  .key { display: inline-flex; align-items: center; gap: 6px; color: var(--muted); }
  .key::before { content: ''; width: 10px; height: 3px; border-radius: 2px; background: currentColor; }
  .key.down::before { background: var(--accent); }
  .key.up::before { background: var(--series-up); }
  .readout { font-variant-numeric: tabular-nums; color: var(--text); }
  /* the plot sits in a well: its edges are where the 5-minute window starts and ends */
  .speed-frame {
    position: relative; padding: 10px 12px 6px; border-radius: var(--r-1);
    background: var(--bg2); border: 1px solid var(--line); box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.04);
  }
  .speed-plot { position: relative; height: 112px; cursor: crosshair; touch-action: pan-y; }
  svg { display: block; width: 100%; height: 100%; overflow: visible; }
  .grid { stroke: var(--line); stroke-width: 1; stroke-dasharray: 2 4; }
  .area.down { fill: var(--accent); opacity: 0.16; }
  .line { fill: none; stroke-width: 1.75; stroke-linejoin: round; stroke-linecap: round; }
  .line.down { stroke: var(--accent); }
  .line.up { stroke: var(--series-up); }
  .axis { position: absolute; left: 14px; z-index: 1; font-size: 11px; line-height: 14px; color: var(--muted); font-variant-numeric: tabular-nums; pointer-events: none; }
  .y-top { top: 15px; }
  .y-mid { top: 69px; }
  .x-axis { display: flex; justify-content: space-between; margin-top: 4px; font-size: 11px; line-height: 14px; color: var(--muted); }
  .cursor { position: absolute; top: 0; bottom: 0; width: 1px; background: var(--muted); pointer-events: none; }
  .speed-empty { position: absolute; inset: 0; display: grid; place-items: center; pointer-events: none; }
</style>
