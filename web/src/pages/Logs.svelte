<script>
  import { onMount, tick } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { copyText } from '../lib/clipboard.js';
  import { tr } from '../lib/i18n.svelte.js';

  let lines = $state([]);
  let last = 0;
  let polling = false; // one at a time, or the same lines come twice
  let paused = $state(false);
  let filter = $state('');
  let follow = $state(true);
  let box;

  async function poll() {
    if (paused || polling || document.hidden) return;
    polling = true;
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
    polling = false;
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
    return new Date(ms).toLocaleTimeString('ru-RU'); // 24 hours in both languages
  }

  function copyAll() {
    copyText(shown.map((l) => `${time(l.t)} ${l.text}`).join('\n')).then(() => ok(tr('Copied', 'Скопировано')), fail);
  }

  function onScroll() {
    follow = box.scrollTop + box.clientHeight >= box.scrollHeight - 20;
  }
</script>

<div class="page-head">
  <h2>{tr('Log', 'Журнал')}</h2>
  <div class="row">
    <input class="search" placeholder={tr('Filter', 'Фильтр')} aria-label={tr('Filter', 'Фильтр')} bind:value={filter} />
    <button onclick={() => (paused = !paused)}>{paused ? tr('Resume', 'Продолжить') : tr('Pause', 'Пауза')}</button>
    <button onclick={() => (lines = [])}>{tr('Clear', 'Очистить')}</button>
    <button onclick={copyAll}>{tr('Copy all', 'Скопировать всё')}</button>
  </div>
</div>
<div class="logbox mono" bind:this={box} onscroll={onScroll}>
  {#each shown as l (l.n)}
    {@const p = parse(l.text)}
    <div class="logline {p.lvl}">
      <span class="log-time">{time(l.t)}</span>
      <span class="log-lvl">{p.tag}</span>
      <span class="log-msg">{#if p.mod}<span class="log-mod">{p.mod}{p.conn ? ` #${p.conn.slice(-4)}` : ''}</span>{/if}{p.msg}</span>
    </div>
  {:else}
    <div class="muted pad">{tr('Nothing here yet', 'Здесь пока пусто')}</div>
  {/each}
</div>
