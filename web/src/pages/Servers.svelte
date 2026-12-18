<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { bytes, speed, duration, delayClass, delayText, date, ago } from '../lib/format.js';
  import Modal from '../components/Modal.svelte';
  import JsonEditor from '../components/JsonEditor.svelte';

  let status = $state(null);
  let servers = $state([]);
  let selectedId = $state('');
  let subs = $state([]);
  let search = $state('');
  let collapsed = $state({});
  let busy = $state(false);

  let showImport = $state(false);
  let importText = $state('');
  let importName = $state('');
  let importing = $state(false);

  let editing = $state(null); // {id, name, kind, json, link}
  let menuFor = $state('');

  async function loadStatus() {
    try {
      status = await api.get('/api/status');
    } catch {}
  }
  async function loadServers() {
    try {
      const r = await api.get('/api/servers');
      servers = r.servers;
      selectedId = r.selectedId;
    } catch {}
  }
  async function loadSubs() {
    try {
      subs = (await api.get('/api/subscriptions')).subscriptions;
    } catch {}
  }

  onMount(() => {
    loadStatus();
    loadServers();
    loadSubs();
    const t1 = setInterval(loadStatus, 2000);
    const t2 = setInterval(() => {
      if (servers.some((s) => s.testing)) loadServers();
    }, 1500);
    const close = () => (menuFor = '');
    window.addEventListener('click', close);
    return () => {
      clearInterval(t1);
      clearInterval(t2);
      window.removeEventListener('click', close);
    };
  });

  const groups = $derived.by(() => {
    const q = search.trim().toLowerCase();
    const match = (s) =>
      !q || [s.name, s.address, s.protocol, s.transport].some((v) => (v || '').toLowerCase().includes(q));
    const out = subs.map((sub) => ({ id: sub.id, sub, items: servers.filter((s) => s.subId === sub.id && match(s)) }));
    out.push({ id: '', sub: null, items: servers.filter((s) => !s.subId && match(s)) });
    return out.filter((g) => g.items.length > 0 || (g.sub && !q));
  });

  async function toggle() {
    busy = true;
    try {
      await api.post('/api/connect', { enabled: !status.enabled });
      await loadStatus();
    } catch (e) {
      fail(e);
    } finally {
      busy = false;
    }
  }

  async function select(s) {
    if (s.id === selectedId && status?.enabled) return;
    busy = true;
    try {
      await api.post(`/api/servers/${s.id}/select`);
      selectedId = s.id;
      await loadStatus();
      ok(`Connected to ${s.name}`);
    } catch (e) {
      fail(e);
    } finally {
      busy = false;
    }
  }

  async function test(ids) {
    try {
      await api.post('/api/test', { ids });
      await loadServers();
    } catch (e) {
      fail(e);
    }
  }

  async function refreshSub(sub) {
    try {
      const r = await api.post(`/api/subscriptions/${sub.id}/refresh`);
      ok(`${sub.name}: ${r.added} servers`);
    } catch (e) {
      fail(e);
    }
    loadSubs();
    loadServers();
  }

  async function doImport() {
    importing = true;
    try {
      const r = await api.post('/api/import', { text: importText, name: importName });
      if (r.error) {
        fail(new Error(`Subscription added, but the update failed: ${r.error}`));
      } else {
        ok(`Added ${r.added} server${r.added === 1 ? '' : 's'}`);
      }
      if (r.errors?.length) fail(new Error(`Skipped ${r.errors.length}: ${r.errors[0]}`));
      showImport = false;
      importText = '';
      importName = '';
      await Promise.all([loadServers(), loadSubs(), loadStatus()]);
    } catch (e) {
      fail(e);
    } finally {
      importing = false;
    }
  }

  async function pasteClipboard() {
    try {
      importText = await navigator.clipboard.readText();
    } catch {
      fail(new Error('The browser blocked clipboard access; paste with Ctrl+V'));
    }
  }

  async function openEdit(s) {
    try {
      const r = await api.get(`/api/servers/${s.id}/config`);
      editing = { id: s.id, name: r.name, kind: r.kind, link: r.link, json: JSON.stringify(r.json, null, 2) };
    } catch (e) {
      fail(e);
    }
  }

  async function saveEdit() {
    try {
      await api.put(`/api/servers/${editing.id}`, { name: editing.name, json: JSON.parse(editing.json) });
      ok('Saved');
      editing = null;
      loadServers();
      loadStatus();
    } catch (e) {
      fail(e);
    }
  }

  async function remove(s) {
    if (!confirm(`Delete ${s.name}?`)) return;
    try {
      await api.del(`/api/servers/${s.id}`);
      loadServers();
      loadStatus();
    } catch (e) {
      fail(e);
    }
  }

  function copyLink(s) {
    navigator.clipboard?.writeText(s.link).then(() => ok('Link copied'), fail);
  }

  const traffic = $derived(status?.traffic?.total);
  const observatory = $derived.by(() => {
    const o = status?.traffic?.observatory;
    if (!o || typeof o !== 'object') return [];
    return Object.entries(o).map(([tag, v]) => ({ tag, alive: v.alive, delay: v.delay }));
  });

  function usage(sub) {
    const used = (sub.upload || 0) + (sub.download || 0);
    return { used, pct: sub.total ? Math.min(100, (used / sub.total) * 100) : 0 };
  }
</script>

<section class="hero card" class:on={status?.enabled && status?.xray?.running}>
  <div class="hero-main">
    <button
      class="power"
      class:on={status?.enabled}
      class:pending={status?.enabled && !status?.xray?.running}
      disabled={busy || !status}
      onclick={toggle}
      aria-label={status?.enabled ? 'Disconnect' : 'Connect'}
    >
      <svg viewBox="0 0 24 24" width="34" height="34" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M12 3v8M6.3 6.3a8 8 0 1 0 11.4 0" /></svg>
    </button>
    <div class="hero-text">
      <div class="hero-state">
        {#if !status}
          Loading…
        {:else if status.enabled && status.xray.running}
          Connected
        {:else if status.enabled}
          Starting…
        {:else}
          Disconnected
        {/if}
      </div>
      <div class="hero-server">
        {#if status?.selected}
          {status.selected.name}
          <span class="chips">
            <span class="chip">{status.selected.protocol}</span>
            {#if status.selected.transport}<span class="chip">{status.selected.transport}</span>{/if}
            {#if status.selected.security && status.selected.security !== 'none'}<span class="chip">{status.selected.security}</span>{/if}
          </span>
        {:else}
          <span class="muted">No server selected — add a key or subscription below</span>
        {/if}
      </div>
      {#if status?.xray?.lastError}
        <div class="error-text small">{status.xray.lastError}</div>
      {/if}
    </div>
  </div>
  {#if status?.xray?.running}
    <div class="hero-stats">
      <div><span class="label">↓ Download</span><b>{speed(traffic?.downRate)}</b><span class="muted small">{bytes(traffic?.down)}</span></div>
      <div><span class="label">↑ Upload</span><b>{speed(traffic?.upRate)}</b><span class="muted small">{bytes(traffic?.up)}</span></div>
      <div><span class="label">Uptime</span><b>{duration(status.xray.startedAt)}</b><span class="muted small">Xray {status.traffic?.memoryMb ? `· ${status.traffic.memoryMb.toFixed(0)} MB` : ''}</span></div>
    </div>
    {#if observatory.length}
      <div class="observatory">
        <span class="label">Balancer health</span>
        {#each observatory as o}
          <span class="chip {o.alive ? 'good' : 'bad'}">{o.tag} · {o.alive ? `${o.delay} ms` : 'down'}</span>
        {/each}
      </div>
    {/if}
  {/if}
</section>

{#if status?.defaultPass}
  <div class="banner warn">You are using the default password. <a href="#/settings">Change it in Settings</a>.</div>
{/if}

<div class="toolbar">
  <input class="search" placeholder="Search servers" bind:value={search} />
  <div class="spacer"></div>
  <button class="ghost" onclick={() => test([])} disabled={!servers.length}>Test all</button>
  <button class="primary" onclick={() => (showImport = true)}>+ Add</button>
</div>

{#if !servers.length && !subs.length}
  <div class="empty card">
    <h3>No servers yet</h3>
    <p class="muted">Add a subscription URL, share links (vless://, vmess://, trojan://, ss://, hy2://) or a complete Xray JSON config.</p>
    <button class="primary" onclick={() => (showImport = true)}>+ Add servers</button>
  </div>
{/if}

{#each groups as g (g.id)}
  <section class="group">
    <header class="group-head">
      <button class="group-toggle" onclick={() => (collapsed[g.id] = !collapsed[g.id])}>
        <span class="caret" class:closed={collapsed[g.id]}>▾</span>
        <span class="group-name">{g.sub ? g.sub.name || g.sub.url : 'Manual'}</span>
        <span class="muted small">{g.items.length}</span>
      </button>
      {#if g.sub}
        {@const u = usage(g.sub)}
        <div class="group-meta small">
          {#if g.sub.total}
            <span class="usage"><span class="usage-bar"><span style="width:{u.pct}%"></span></span>{bytes(u.used)} / {bytes(g.sub.total)}</span>
          {:else if u.used}
            <span>{bytes(u.used)} used</span>
          {/if}
          {#if g.sub.expire}<span class:error-text={g.sub.expire * 1000 < Date.now()}>until {date(g.sub.expire)}</span>{/if}
          <span class="muted" title={g.sub.lastError || ''}>{g.sub.lastError ? '⚠ update failed' : `updated ${ago(g.sub.lastUpdate)}`}</span>
        </div>
        <button class="ghost small" onclick={() => test(g.items.map((s) => s.id))}>Test</button>
        <button class="ghost small" onclick={() => refreshSub(g.sub)}>Update</button>
      {/if}
    </header>
    {#if g.sub?.announce}<div class="banner info small">{g.sub.announce}</div>{/if}
    {#if !collapsed[g.id]}
      <div class="server-list">
        {#each g.items as s (s.id)}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <div class="server" class:selected={s.id === selectedId} onclick={() => select(s)}>
            <span class="dot" class:live={s.id === selectedId && status?.enabled && status?.xray?.running}></span>
            <div class="server-main">
              <div class="server-name">{s.name}</div>
              <div class="server-sub muted small">
                <span class="chip">{s.protocol}</span>
                {#if s.transport}<span class="chip">{s.transport}</span>{/if}
                {#if s.security && s.security !== 'none'}<span class="chip">{s.security}</span>{/if}
                {#if s.kind === 'json'}<span class="chip accent">Xray JSON</span>{/if}
                <span class="addr">{s.address}{s.port ? `:${s.port}` : ''}</span>
              </div>
            </div>
            <button class="delay {delayClass(s.delay)}" onclick={(e) => { e.stopPropagation(); test([s.id]); }} title="Test delay">
              {#if s.testing}<span class="spinner small"></span>{:else}{delayText(s.delay)}{/if}
            </button>
            <div class="menu-wrap">
              <button class="icon" aria-label="More" onclick={(e) => { e.stopPropagation(); menuFor = menuFor === s.id ? '' : s.id; }}>⋯</button>
              {#if menuFor === s.id}
                <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
                <div class="menu" onclick={(e) => { e.stopPropagation(); menuFor = ''; }}>
                  <button onclick={() => openEdit(s)}>Edit</button>
                  {#if s.link}<button onclick={() => copyLink(s)}>Copy link</button>{/if}
                  <button class="danger" onclick={() => remove(s)}>Delete</button>
                </div>
              {/if}
            </div>
          </div>
        {:else}
          <div class="muted small pad">No servers{g.sub?.lastError ? `: ${g.sub.lastError}` : ''}</div>
        {/each}
      </div>
    {/if}
  </section>
{/each}

{#if showImport}
  <Modal title="Add servers" onClose={() => (showImport = false)}>
    <p class="muted small">
      Paste a subscription URL, one or more share links, or an Xray JSON config (a single config or an array, as Remnawave serves it).
    </p>
    <textarea class="mono" rows="10" spellcheck="false" bind:value={importText} placeholder="https://sub.example.com/abc…&#10;vless://…&#10;&#123; &quot;outbounds&quot;: [ … ] &#125;"></textarea>
    <label class="mt">
      Name <span class="muted">(optional)</span>
      <input bind:value={importName} placeholder="Taken from the subscription or link" />
    </label>
    {#snippet footer()}
      <button class="ghost" onclick={pasteClipboard}>Paste from clipboard</button>
      <div class="spacer"></div>
      <button class="ghost" onclick={() => (showImport = false)}>Cancel</button>
      <button class="primary" disabled={!importText.trim() || importing} onclick={doImport}>{importing ? 'Adding…' : 'Add'}</button>
    {/snippet}
  </Modal>
{/if}

{#if editing}
  <Modal title="Edit server" wide onClose={() => (editing = null)}>
    <label>
      Name
      <input bind:value={editing.name} />
    </label>
    <div class="label mt">{editing.kind === 'json' ? 'Complete Xray config' : 'Xray outbound'}</div>
    {#if editing.kind === 'json'}
      <p class="muted small">Its inbounds are replaced by the TUN when it runs; routing, DNS, balancers and observatory are used as they are.</p>
    {/if}
    <JsonEditor bind:value={editing.json} rows={22} />
    {#snippet footer()}
      <div class="spacer"></div>
      <button class="ghost" onclick={() => (editing = null)}>Cancel</button>
      <button class="primary" onclick={saveEdit}>Save</button>
    {/snippet}
  </Modal>
{/if}
