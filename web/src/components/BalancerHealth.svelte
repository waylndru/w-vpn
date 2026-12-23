<script>
  // The servers a balancer chooses from: their names (not proxy-2…), the
  // observatory's delay for each, and the one the balancer picks now, as Xray
  // itself reports it (not guessed from traffic: the observatory's probes
  // pass through every server and would light each one up in turn).
  import { flip } from 'svelte/animate';
  import { fade } from 'svelte/transition';
  import { T, m } from '../lib/motion.js';
  import { tr } from '../lib/i18n.svelte.js';
  import { speed } from '../lib/format.js';

  let { nodes = [], picks = [], observatory = null, outbounds = {} } = $props();

  const rows = $derived.by(() => {
    const obs = observatory && typeof observatory === 'object' ? observatory : {};
    const list = nodes.length ? nodes : Object.keys(obs).map((tag) => ({ tag }));
    return list
      .map((n) => {
        const o = obs[n.tag];
        const c = outbounds?.[n.tag];
        const state = !o ? 'waiting' : o.alive ? 'up' : 'down';
        return {
          tag: n.tag,
          name: n.name || n.tag,
          state,
          delay: o?.delay || 0,
          active: picks.includes(n.tag),
          rate: c ? (c.downRate || 0) + (c.upRate || 0) : 0,
        };
      })
      .sort((a, b) => {
        const rank = { up: 0, waiting: 1, down: 2 };
        // the picked server leads; when the pick changes, the rows trade places
        return b.active - a.active || rank[a.state] - rank[b.state] || a.delay - b.delay || a.name.localeCompare(b.name);
      });
  });

  const upCount = $derived(rows.filter((r) => r.state === 'up').length);
  const waiting = $derived(rows.length > 0 && rows.every((r) => r.state === 'waiting'));
</script>

<div class="balancer">
  <div class="balancer-head small">
    <span class="label">{tr('Balancer', 'Балансировщик')}</span>
    <span class="muted">{waiting ? tr('checking servers…', 'проверяет серверы…') : tr(`${upCount} of ${rows.length} reachable`, `доступно ${upCount} из ${rows.length}`)}</span>
  </div>
  <ul class="balancer-list">
    {#each rows as r (r.tag)}
      <li
        class="node {r.state}"
        class:active={r.active}
        animate:flip={m(T.reveal)}
        in:fade={m(T.mid)}
        title={r.active ? tr('The balancer sends new connections here', 'Новые соединения идут сюда') : r.state === 'down' ? tr('Not reachable', 'Недоступен') : ''}
      >
        <span class="node-dot"></span>
        <span class="node-name">{r.name}</span>
        <span class="node-value">
          {#if r.state === 'waiting'}
            <span class="shimmer"></span>
          {:else if r.state === 'down'}
            {tr('down', 'нет связи')}
          {:else if r.active}
            {speed(r.rate)}
          {:else}
            {r.delay} {tr('ms', 'мс')}
          {/if}
        </span>
      </li>
    {/each}
  </ul>
</div>

<style>
  .balancer { margin-top: var(--hero-pad, 20px); }
  .balancer-head { display: flex; align-items: baseline; gap: 10px; margin-bottom: 8px; }
  .balancer-list {
    list-style: none; margin: 0; padding: 0;
    display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: 2px 16px;
  }
  .node {
    display: flex; align-items: center; gap: 8px; height: 30px; padding: 0 10px; border-radius: var(--r-1);
    font-size: 13px; line-height: 18px; transition: background var(--t-mid) var(--ease), opacity var(--t-mid);
  }
  .node-dot { width: 7px; height: 7px; border-radius: 50%; flex-shrink: 0; background: var(--muted); }
  .node.up .node-dot { background: var(--good); }
  .node.down { opacity: 0.5; }
  .node.down .node-dot { background: var(--bad); }
  .node-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .node-value { color: var(--muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .node.down .node-value { color: var(--bad); }
  /* the node in use: the same raised glass as the lens */
  .node.active { background: var(--card2); box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.12); }
  .node.active .node-dot { background: var(--accent); box-shadow: 0 0 8px var(--accent); }
  .node.active .node-value { color: var(--accent); }
</style>
