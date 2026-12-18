<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { bytes, speed, duration, delayClass, delayText, date, ago, time } from '../lib/format.js';
  import Modal from '../components/Modal.svelte';
  import JsonEditor from '../components/JsonEditor.svelte';
  import ImportModal from '../components/ImportModal.svelte';
  import { slide, fade, scale } from 'svelte/transition';
  import { lens } from '../lib/lens.js';
  import { T, m, ms, ease, spring, steadyBelow } from '../lib/motion.js';
  import { Tween } from 'svelte/motion';
  import Icon from '../components/Icon.svelte';
  import SpeedChart from '../components/SpeedChart.svelte';
  import DelaySpark from '../components/DelaySpark.svelte';
  import { live, refreshStatus, markSwitching } from '../lib/status.svelte.js';
  import BalancerHealth from '../components/BalancerHealth.svelte';

  const status = $derived(live.status);
  let servers = $state([]);
  let selectedId = $state('');
  let subs = $state([]);
  let search = $state('');
  let collapsed = $state({});
  let busy = $state(false);

  let showImport = $state(false);

  let editing = $state(null); // {id, name, kind, json, link}
  let menuFor = $state('');

  const loadStatus = refreshStatus;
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
    loadServers();
    loadSubs();
    // while a test runs, every 1.5 s; otherwise every 6 s, which picks up
    // background test results (and keeps the pulses moving)
    let ticks = 0;
    const t2 = setInterval(() => {
      ticks++;
      if (document.hidden) return;
      if (servers.some((s) => s.testing) || ticks % 4 === 0) loadServers();
    }, 1500);
    const close = () => (menuFor = '');
    window.addEventListener('click', close);
    return () => {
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

  let switching = $state(false);
  let switchingTimer = 0;

  async function select(s) {
    if (s.id === selectedId && status?.enabled) return;
    const prev = selectedId;
    // the lens moves at once; the card stays "connected" while Xray restarts
    selectedId = s.id;
    if (running) {
      markSwitching();
      switching = true;
      clearTimeout(switchingTimer);
      switchingTimer = setTimeout(() => (switching = false), 800);
    }
    busy = true;
    try {
      await api.post(`/api/servers/${s.id}/select`);
      await loadStatus();
      ok(`Connected to ${s.name}`);
    } catch (e) {
      selectedId = prev;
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

  let refreshing = $state({});

  async function refreshSub(sub) {
    refreshing[sub.id] = true;
    try {
      const r = await api.post(`/api/subscriptions/${sub.id}/refresh`);
      ok(`${sub.name}: ${r.added} servers`);
    } catch (e) {
      fail(e);
    }
    refreshing[sub.id] = false;
    loadSubs();
    loadServers();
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
  // the numbers flow from one reading to the next instead of jumping every 2 s
  const flow = { duration: ms(T.slow), easing: ease };
  const downRate = Tween.of(() => traffic?.downRate || 0, flow);
  const upRate = Tween.of(() => traffic?.upRate || 0, flow);
  const cpuRouter = Tween.of(() => (status?.cpu?.ok ? status.cpu.router : 0), flow);
  const running = $derived(live.running);

  // play the "connected" moment only on a change seen here, not on every page load
  let wasRunning = null;
  let connectedNow = $state(false);
  let connectedTimer = 0;
  $effect(() => {
    const r = running;
    if (!status) return;
    if (wasRunning === false && r) {
      connectedNow = true;
      clearTimeout(connectedTimer);
      connectedTimer = setTimeout(() => (connectedNow = false), 1200);
    }
    wasRunning = r;
  });
  // shown with the stats: its names come from the config at once, the
  // delays follow when the observatory has measured
  // (the list follows the chosen server's config, so it goes at once when the
  // new server has no balancer, without waiting for Xray's numbers to reset)
  const balancerShown = $derived(!!status?.balancer?.length);

  function usage(sub) {
    const used = (sub.upload || 0) + (sub.download || 0);
    return { used, pct: sub.total ? Math.min(100, (used / sub.total) * 100) : 0 };
  }
</script>

<section class="hero card" use:steadyBelow class:on={running} class:connected-now={connectedNow} class:switching>
  <div class="hero-main">
    <button
      class="power"
      class:on={status?.enabled}
      class:pending={status?.enabled && !running}
      disabled={busy || !status}
      onclick={toggle}
      aria-label={status?.enabled ? 'Disconnect' : 'Connect'}
    >
      <svg viewBox="0 0 24 24" width="34" height="34" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M12 3v8M6.3 6.3a8 8 0 1 0 11.4 0" /></svg>
      <svg class="power-ring" viewBox="0 0 100 100" aria-hidden="true"><circle cx="50" cy="50" r="47" /></svg>
    </button>
    <div class="hero-text">
      <div class="hero-state">
        {#if !status}
          Loading…
        {:else if running}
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
  {#if running}
    <div class="hero-live" transition:slide={m(T.reveal)}>
    <div class="hero-stats">
      <div><span class="label"><Icon name="down" size={13} />Download</span><b>{speed(downRate.current)}</b><span class="muted small">{bytes(traffic?.down)} total</span></div>
      <div><span class="label"><Icon name="up" size={13} />Upload</span><b>{speed(upRate.current)}</b><span class="muted small">{bytes(traffic?.up)} total</span></div>
      <div><span class="label">Uptime</span><b>{duration(status.xray.startedAt)}</b><span class="muted small">since {time(status.xray.startedAt)}</span></div>
      <div title="Load across all {status.cpu?.cores || ''} cores of the router">
        <span class="label">Router CPU</span>
        <b>{status.cpu?.ok ? `${cpuRouter.current.toFixed(0)}%` : '—'}</b>
        <span class="muted small">Xray {status.cpu?.ok ? `${status.cpu.xray.toFixed(0)}%` : '—'}{status.traffic?.memoryMb ? `, ${status.traffic.memoryMb.toFixed(0)} MB` : ''}</span>
      </div>
    </div>
    <SpeedChart />
    {#if balancerShown}
      <div transition:slide={m(T.reveal)}>
        <BalancerHealth nodes={status.balancer || []} picks={status.balancerPick || []} observatory={status.traffic?.observatory} outbounds={status.traffic?.outbounds} />
      </div>
    {/if}
    </div>
  {/if}
</section>

{#if status?.defaultPass}
  <div class="banner warn">You are using the default password. <a href="#/settings">Change it in Settings</a>.</div>
{/if}

<div class="toolbar">
  <input class="search" placeholder="Search servers" aria-label="Search servers" bind:value={search} />
</div>

{#if !servers.length && !subs.length}
  <div class="empty card">
    <h3>No servers yet</h3>
    <p class="muted">Add a subscription URL, share links (vless://, vmess://, trojan://, ss://, hy2://) or a complete Xray JSON config.</p>
    <button class="primary" onclick={() => (showImport = true)}><Icon name="plus" />Add servers</button>
  </div>
{/if}

{#each groups as g (g.id)}
  <section class="group">
    <header class="group-head">
      <button class="group-toggle" aria-expanded={!collapsed[g.id]} onclick={() => (collapsed[g.id] = !collapsed[g.id])}>
        <span class="caret" class:closed={collapsed[g.id]}><Icon name="chevron" /></span>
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
          {#if g.sub.lastError}
            <span class="warn-text with-icon" title={g.sub.lastError}><Icon name="alert" size={14} />Update failed</span>
          {:else}
            <span class="muted">updated {ago(g.sub.lastUpdate)}</span>
          {/if}
        </div>
      {:else}
        <div class="spacer"></div>
      {/if}
      <button class="icon ghost-icon" class:beating={g.items.some((s) => s.testing)} onclick={() => test(g.items.map((s) => s.id))} disabled={!g.items.length} aria-label="Test delay of every server in {g.sub ? g.sub.name || 'this subscription' : 'Manual'}" title="Test delay"><Icon name="pulse" /></button>
      {#if g.sub}
        <button class="icon ghost-icon" class:spinning={refreshing[g.sub.id]} disabled={refreshing[g.sub.id]} onclick={() => refreshSub(g.sub)} aria-label="Update {g.sub.name || 'subscription'}" title="Update subscription"><Icon name="refresh" /></button>
      {/if}
    </header>
    {#if g.sub?.announce}<div class="banner info small">{g.sub.announce}</div>{/if}
    {#if !collapsed[g.id]}
      <div class="server-list" transition:slide={m(T.reveal)} use:lens={{ key: selectedId, selector: `[data-id="${selectedId}"]` }}>
        <span class="lens" aria-hidden="true"></span>
        {#each g.items as s (s.id)}
          <div
            class="server"
            data-id={s.id}
            class:selected={s.id === selectedId}
            role="button"
            tabindex="0"
            aria-pressed={s.id === selectedId}
            onclick={() => select(s)}
            onkeydown={(e) => { if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); select(s); } }}
          >
            <span class="dot" class:live={s.id === selectedId && running}></span>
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
            <DelaySpark history={s.history} />
            <button class="delay {delayClass(s.delay)}" onclick={(e) => { e.stopPropagation(); test([s.id]); }} title="Test delay">
              {#if s.testing}
                <span class="shimmer" aria-label="Testing"></span>
              {:else}
                {#key s.delay}<span in:fade={m(T.mid)}>{delayText(s.delay)}</span>{/key}
              {/if}
            </button>
            <div class="menu-wrap">
              <button class="icon" aria-label="More actions for {s.name}" aria-expanded={menuFor === s.id} onclick={(e) => { e.stopPropagation(); menuFor = menuFor === s.id ? '' : s.id; }}><Icon name="more" size={18} /></button>
              {#if menuFor === s.id}
                <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
                <div class="menu" in:scale={m(T.mid, spring, { start: 0.92 })} out:fade={m(T.fast)} onclick={(e) => { e.stopPropagation(); menuFor = ''; }}>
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
  <ImportModal onClose={() => (showImport = false)} onDone={() => Promise.all([loadServers(), loadSubs(), loadStatus()])} />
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
