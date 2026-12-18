<script>
  // The server's recent delay tests as a pulse line, oldest on the left.
  // Failed tests break the line and leave a red tick at the top, so a flaky
  // server reads as broken, not as fast.
  let { history = [] } = $props();

  const N = 16;
  const W = 112;
  const H = 22;

  const pts = $derived.by(() => {
    const h = history.slice(-N);
    const ok = h.filter((d) => d > 0);
    const max = Math.max(300, ...ok);
    const step = W / (N - 1);
    const off = (N - h.length) * step;
    return h.map((d, i) => ({ x: off + i * step, y: d > 0 ? H - 2 - (d / max) * (H - 5) : 2, fail: d <= 0 }));
  });

  const line = $derived.by(() => {
    let out = '';
    let pen = false;
    for (const p of pts) {
      if (p.fail) {
        pen = false;
        continue;
      }
      out += `${pen ? 'L' : 'M'}${p.x.toFixed(1)},${p.y.toFixed(1)}`;
      pen = true;
    }
    return out;
  });

  // a new result slides the line one step left, as on a heart monitor
  let shift = $state(0);
  let gliding = $state(false);
  let prevSig = '';
  const sig = $derived(history.join(','));
  $effect(() => {
    const now = sig;
    if (prevSig && now !== prevSig) {
      gliding = false;
      shift = W / (N - 1);
      requestAnimationFrame(() =>
        requestAnimationFrame(() => {
          gliding = true;
          shift = 0;
        }),
      );
    }
    prevSig = now;
  });

  const last = $derived(pts.length && !pts[pts.length - 1].fail ? pts[pts.length - 1] : null);

  const summary = $derived.by(() => {
    if (!history.length) return '';
    const ok = history.filter((d) => d > 0);
    const avg = ok.length ? Math.round(ok.reduce((a, b) => a + b, 0) / ok.length) : 0;
    const fails = history.length - ok.length;
    return `Last ${history.length} tests: ${ok.length ? `${ok.length} answered, average ${avg} ms` : 'none answered'}${fails && ok.length ? `, ${fails} failed` : ''}`;
  });
</script>

{#if history.length > 1}
  <svg class="spark" viewBox="0 0 {W} {H}" width={W} height={H} role="img" aria-label={summary}>
    <title>{summary}</title>
    <line class="base" x1="0" x2={W} y1={H - 0.5} y2={H - 0.5} />
    <g class="series" class:gliding style:transform="translateX({shift}px)">
      <path d={line} />
      {#each pts as p}
        {#if p.fail}<line class="fail" x1={p.x} x2={p.x} y1="1" y2="6" />{/if}
      {/each}
      {#key sig}
        {#if last}<circle cx={last.x} cy={last.y} r="2" />{/if}
      {/key}
    </g>
  </svg>
{/if}

<style>
  .spark { flex-shrink: 0; display: block; overflow: visible; }
  .base { stroke: var(--line); stroke-width: 1; }
  path { fill: none; stroke: var(--muted); stroke-width: 1.4; stroke-linejoin: round; stroke-linecap: round; }
  circle { fill: var(--text); animation: dot-in var(--t-mid) var(--ease) var(--t-fast) backwards; }
  @keyframes dot-in { from { opacity: 0; transform: scale(0.3); } }
  circle { transform-box: fill-box; transform-origin: center; }
  .series.gliding { transition: transform var(--t-reveal) var(--ease); }
  .fail { stroke: var(--bad); stroke-width: 1.6; stroke-linecap: round; }
  /* a phone has no room for it next to the name */
  @media (max-width: 760px) { .spark { display: none; } }
</style>
