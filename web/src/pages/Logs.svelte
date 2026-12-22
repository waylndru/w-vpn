<script>
  import { onMount, tick } from 'svelte';
  import { api } from '../lib/api.js';

  let lines = $state([]);
  let last = 0;
  let paused = $state(false);
  let filter = $state('');
  let follow = $state(true);
  let box;

  async function poll() {
    if (paused || document.hidden) return;
    try {
      const r = await api.get(`/api/logs?since=${last}`);
      if (r.lines.length) {
        last = r.lines[r.lines.length - 1].n;
        lines = [...lines, ...r.lines].slice(-3000);
        if (follow) {
          await tick();
          box?.scrollTo(0, box.scrollHeight);
        }
      }
    } catch {}
  }

  onMount(() => {
    poll();
    const t = setInterval(poll, 1500);
    document.addEventListener('visibilitychange', poll);
    return () => {
      clearInterval(t);
      document.removeEventListener('visibilitychange', poll);
    };
  });

  const shown = $derived(
    filter ? lines.filter((l) => l.text.toLowerCase().includes(filter.toLowerCase())) : lines,
  );

  // Xray writes "2026/12/18 11:58:55.259 [Info] [3344656998] app/dns: message".
  // The date repeats our own time column, so it is dropped; the rest is split
  // into columns that line up from one line to the next.
  const XRAY = /^\d{4}\/\d\d\/\d\d \d\d:\d\d:\d\d(?:\.\d+)? \[(\w+)\] (?:\[(\d+)\] )?(?:([\w./-]+): )?([\s\S]*)$/;

  function parse(text) {
    if (text.startsWith('[w-vpn] ')) {
      const msg = text.slice(8);
      return { lvl: /failed|error|cannot|can't/i.test(msg) ? 'err' : 'app', tag: 'w-vpn', conn: '', mod: '', msg };
    }
    const m = XRAY.exec(text);
    if (!m) return { lvl: /\berror\b|failed|rejected/i.test(text) ? 'err' : '', tag: '', conn: '', mod: '', msg: text };
    const lvl = { Error: 'err', Warning: 'warn', Debug: 'debug' }[m[1]] || '';
    return { lvl, tag: m[1].toLowerCase(), conn: m[2] || '', mod: m[3] || '', msg: m[4] };
  }

  function time(ms) {
    return new Date(ms).toLocaleTimeString();
  }

  function onScroll() {
    follow = box.scrollTop + box.clientHeight >= box.scrollHeight - 20;
  }
</script>

<div class="page-head">
  <h2>Logs</h2>
  <div class="row">
    <input class="search" placeholder="Filter" bind:value={filter} />
    <button class="ghost" onclick={() => (paused = !paused)}>{paused ? 'Resume' : 'Pause'}</button>
    <button class="ghost" onclick={() => (lines = [])}>Clear</button>
  </div>
</div>
<p class="muted small">Xray and app messages. Log level and the access log (one line per connection) are set in Settings.</p>

<div class="logbox mono" bind:this={box} onscroll={onScroll}>
  {#each shown as l (l.n)}
    {@const p = parse(l.text)}
    <div class="logline {p.lvl}">
      <span class="log-time">{time(l.t)}</span>
      <span class="log-lvl">{p.tag}</span>
      <span class="log-msg">{#if p.mod}<span class="log-mod">{p.mod}{p.conn ? ` #${p.conn.slice(-4)}` : ''}</span>{/if}{p.msg}</span>
    </div>
  {:else}
    <div class="muted pad">No messages yet.</div>
  {/each}
</div>
