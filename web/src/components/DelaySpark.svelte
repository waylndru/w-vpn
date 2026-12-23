<script>
  // The server's recent delay tests as bars, the newest on the right; a failed
  // one is a red dot.
  import { tr } from '../lib/i18n.svelte.js';
  let { history = [] } = $props();

  const N = 12;
  const STEP = 5;
  const BAR = 3;
  const W = N * STEP;
  const H = 18;

  const bars = $derived.by(() => {
    const h = history.slice(-N);
    return h.map((d, i) => {
      const fail = d <= 0;
      const height = fail ? BAR : Math.min(1, Math.max(0.12, d / 800)) * H;
      return { x: W - (h.length - i) * STEP, y: H - height, height, fail };
    });
  });

  const summary = $derived.by(() => {
    const ok = history.filter((d) => d > 0);
    const avg = ok.length ? Math.round(ok.reduce((a, b) => a + b, 0) / ok.length) : 0;
    const n = history.length;
    return tr(
      `Last tests: ${n}, answered: ${ok.length}${avg ? `, ${avg} ms on average` : ''}`,
      `Последних проверок: ${n}, с ответом: ${ok.length}${avg ? `, в среднем ${avg} мс` : ''}`,
    );
  });
</script>

{#if history.length > 1}
  <svg class="spark" viewBox="0 0 {W} {H}" width={W} height={H} role="img" aria-label={summary}>
    <title>{summary}</title>
    {#each bars as b}<rect class:fail={b.fail} x={b.x} y={b.y} width={BAR} height={b.height} rx="1.5" />{/each}
  </svg>
{/if}

<style>
  .spark { flex-shrink: 0; display: block; opacity: 0.7; }
  rect { fill: var(--accent); transition: y var(--t-mid) var(--ease), height var(--t-mid) var(--ease); }
  rect.fail { fill: var(--bad); }
  /* a phone has no room for it next to the name */
  @media (max-width: 760px) { .spark { display: none; } }
</style>
