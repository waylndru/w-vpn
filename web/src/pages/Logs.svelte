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
    if (paused) return;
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
    return () => clearInterval(t);
  });

  const shown = $derived(
    filter ? lines.filter((l) => l.text.toLowerCase().includes(filter.toLowerCase())) : lines,
  );

  function level(text) {
    if (/\[(Error|error)\]|failed|rejected|Failed/.test(text)) return 'err';
    if (/\[Warning\]/.test(text)) return 'warn';
    if (text.startsWith('[w-vpn]')) return 'app';
    return '';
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
    <div class="logline {level(l.text)}"><span class="muted">{time(l.t)}</span> {l.text}</div>
  {:else}
    <div class="muted">No messages yet.</div>
  {/each}
</div>
