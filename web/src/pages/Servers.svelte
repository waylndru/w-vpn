<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { bytes, speed, duration, delayClass, delayText, date, ago, time, subName, ends } from '../lib/format.js';
  import { ask } from '../lib/confirm.svelte.js';
  import { copyText } from '../lib/clipboard.js';
  import { tr, countServers } from '../lib/i18n.svelte.js';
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
  let loaded = $state(false);
  let search = $state('');
  let collapsed = $state({});
  let busy = $state(false);

  let showImport = $state(false);

  let renaming = $state(null); // {id, name}
  let editing = $state(null); // {id, name, kind, json, before}
  let menuFor = $state('');

  let known = ''; // the server the router has chosen
  let wanted = ''; // the one clicked last, until the router has it
  let picks = 0; // clicks and their ends: a list asked for before one is out of date

  const loadStatus = refreshStatus;
  async function loadServers() {
    const asked = picks;
    try {
      const r = await api.get('/api/servers', 20_000);
      servers = r.servers;
      if (asked === picks && !wanted) selectedId = known = r.selectedId;
    } catch {}
  }
  async function loadSubs() {
    try {
      subs = (await api.get('/api/subscriptions')).subscriptions;
    } catch {}
  }

  onMount(() => {
    Promise.all([loadServers(), loadSubs()]).then(() => (loaded = true));
    // while a test runs, every 1.5 s; otherwise every 6 s, which picks up
    // background test results (and keeps the pulses moving)
    let ticks = 0;
    const t2 = setInterval(() => {
      ticks++;
      if (document.hidden || live.silent) return;
      if (servers.some((s) => s.testing) || ticks % 4 === 0) loadServers();
    }, 1500);
    const close = () => (menuFor = '');
    window.addEventListener('click', close);
    return () => {
      clearInterval(t2);
      window.removeEventListener('click', close);
    };
  });

  const q = $derived(search.trim().toLowerCase());
  const groups = $derived.by(() => {
    const match = (s) =>
      !q || [s.name, s.address, s.protocol, s.transport, s.security].some((v) => (v || '').toLowerCase().includes(q));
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
    const underWay = !!wanted;
    // the lens moves at once; the card stays "connected" while Xray restarts
    selectedId = wanted = s.id;
    picks++;
    if (running) {
      markSwitching();
      switching = true;
      clearTimeout(switchingTimer);
      switchingTimer = setTimeout(() => (switching = false), 800);
    }
    if (underWay) return; // one at a time: the loop below takes the last one clicked
    busy = true;
    for (let id = ''; wanted !== id; ) {
      id = wanted;
      try {
        await api.post(`/api/servers/${id}/select`, {}, 300_000);
        known = id;
      } catch (e) {
        fail(e);
      }
    }
    wanted = '';
    selectedId = known;
    picks++;
    loadServers();
    await loadStatus();
    busy = false;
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
      ok(`${subName(sub)}: ${countServers(r.added)}`);
    } catch (e) {
      fail(e);
    }
    refreshing[sub.id] = false;
    loadSubs();
    loadServers();
  }

  async function saveName() {
    try {
      await api.put(`/api/servers/${renaming.id}`, { name: renaming.name.trim() });
      renaming = null;
      loadServers();
      loadStatus();
    } catch (e) {
      fail(e);
    }
  }

  async function openConfig(s) {
    try {
      const r = await api.get(`/api/servers/${s.id}/config`);
      const json = JSON.stringify(r.json, null, 2);
      editing = { id: s.id, name: s.name, kind: r.kind, json, before: json };
    } catch (e) {
      fail(e);
    }
  }

  async function saveConfig() {
    try {
      if (editing.json !== editing.before) {
        await api.put(`/api/servers/${editing.id}`, { json: JSON.parse(editing.json) });
        ok(tr('Saved', 'Сохранено'));
        loadServers();
        loadStatus();
      }
      editing = null;
    } catch (e) {
      fail(e);
    }
  }

  async function remove(s) {
    const yes = await ask({
      title: tr('Delete the server?', 'Удалить сервер?'),
      text: s.subId ? tr(`${s.name}. The next update of its subscription brings it back.`, `${s.name}. Следующее обновление подписки вернёт его.`) : s.name,
      accept: tr('Delete', 'Удалить'),
      danger: true,
    });
    if (!yes) return;
    try {
      await api.del(`/api/servers/${s.id}`);
    } catch (e) {
      fail(e);
    }
    loadServers();
    loadStatus();
  }

  function copyLink(s) {
    copyText(s.link).then(() => ok(tr('Link copied', 'Ссылка скопирована')), fail);
  }

  const details = (s) => [...new Set([s.protocol, s.transport, s.security])].filter((x) => x && x !== 'none').join(' · ');

  const traffic = $derived(status?.traffic?.total);
  // seconds of the uptime, between two polls
  let clock = $state(0);
  $effect(() => {
    if (!running) return;
    const t = setInterval(() => clock++, 1000);
    return () => clearInterval(t);
  });
  const uptime = $derived((clock, duration(status?.xray?.startedAt)));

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
    if (!status || live.silent) return;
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
      class:on={status?.enabled && !live.silent}
      class:pending={status?.enabled && !running && !live.silent}
      disabled={busy || !status || live.silent}
      onclick={toggle}
      aria-label={status?.enabled ? tr('Disconnect', 'Отключить') : tr('Connect', 'Подключить')}
    >
      <svg viewBox="0 0 24 24" width="34" height="34" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M12 3v8M6.3 6.3a8 8 0 1 0 11.4 0" /></svg>
      <svg class="power-ring" viewBox="0 0 100 100" aria-hidden="true"><circle cx="50" cy="50" r="47" /></svg>
    </button>
    <div class="hero-body">
      <div class="hero-text">
        <div class="hero-state">
          {#if live.silent}
            {tr('The router does not answer', 'Роутер не отвечает')}
          {:else if !status}
            …
          {:else if running}
            {tr('Connected', 'Подключено')}
          {:else if status.enabled}
            {tr('Connecting…', 'Подключение…')}
          {:else}
            {tr('Disconnected', 'Отключено')}
          {/if}
        </div>
        <div class="hero-server muted">{live.silent ? tr(`${location.host}. The page keeps trying.`, `${location.host}. Страница продолжает пробовать.`) : status ? status.selected?.name || tr('No server chosen', 'Сервер не выбран') : ''}</div>
        {#if status?.xray?.lastError && !live.silent}
          <div class="error-text small">{status.xray.lastError}</div>
        {/if}
      </div>
      {#if running}
        <div class="hero-live" transition:slide={m(T.reveal)}>
          <div class="hero-stats">
            <div><span class="label"><span class="tint-down"><Icon name="down" size={13} /></span>{tr('Download', 'Приём')}</span><b>{speed(downRate.current)}</b><span class="muted small">{bytes(traffic?.down)}</span></div>
            <div><span class="label"><span class="tint-up"><Icon name="up" size={13} /></span>{tr('Upload', 'Отдача')}</span><b>{speed(upRate.current)}</b><span class="muted small">{bytes(traffic?.up)}</span></div>
            <div><span class="label">{tr('Uptime', 'Время работы')}</span><b>{uptime}</b><span class="muted small">{tr('since', 'с')} {time(status.xray.startedAt)}</span></div>
            <div>
              <span class="label">{tr('CPU', 'Процессор')}</span>
              <b>{status.cpu?.ok ? `${cpuRouter.current.toFixed(0)}%` : '—'}</b>
              <span class="muted small">Xray {status.cpu?.ok ? `${status.cpu.xray.toFixed(0)}%` : '—'}{status.traffic?.memoryMb ? ` · ${status.traffic.memoryMb.toFixed(0)} ${tr('MB', 'МБ')}` : ''}</span>
            </div>
          </div>
          <SpeedChart />
        </div>
      {/if}
    </div>
  </div>
  {#if running && balancerShown}
    <div transition:slide={m(T.reveal)}>
      <BalancerHealth nodes={status.balancer || []} picks={status.balancerPick || []} observatory={status.traffic?.observatory} outbounds={status.traffic?.outbounds} />
    </div>
  {/if}
</section>

{#if status?.defaultPass}
  <div class="banner warn">{tr('The password is still the default one.', 'Пароль всё ещё стандартный.')} <a href="#/settings">{tr('Change it in Settings', 'Сменить в настройках')}</a></div>
{/if}

<div class="toolbar">
  <input class="search" placeholder={tr('Search servers', 'Найти сервер')} aria-label={tr('Search servers', 'Найти сервер')} bind:value={search} />
  <div class="spacer"></div>
  <button onclick={() => test([])} disabled={!servers.length}><Icon name="pulse" />{tr('Test all', 'Проверить все')}</button>
  <button class="primary" onclick={() => (showImport = true)}><Icon name="plus" />{tr('Add', 'Добавить')}</button>
</div>

{#if loaded && !servers.length && !subs.length}
  <div class="empty card">
    <h3>{tr('No servers yet', 'Серверов пока нет')}</h3>
    <p class="muted">{tr('Add a subscription address, a server link (vless, vmess, trojan, ss, hy2) or an Xray config.', 'Добавьте адрес подписки, ссылку на сервер (vless, vmess, trojan, ss, hy2) или конфиг Xray.')}</p>
    <button class="primary" onclick={() => (showImport = true)}>{tr('Add', 'Добавить')}</button>
  </div>
{:else if loaded}
<div class="card list">
{#each groups as g (g.id)}
  {@const open = !collapsed[g.id] || !!q}
  {@const name = g.sub ? subName(g.sub) : tr('Added by hand', 'Добавлены вручную')}
  <section class="group">
    <header class="group-head">
      <button class="group-toggle" aria-expanded={open} onclick={() => (collapsed[g.id] = !collapsed[g.id])}>
        <span class="caret" class:closed={!open}><Icon name="chevron" /></span>
        <span class="group-name">{name}</span>
        <span class="muted">{g.items.length}</span>
      </button>
      <div class="group-meta small muted">
        {#if g.sub}
          {@const u = usage(g.sub)}
          {#if g.sub.total}<span>{bytes(u.used)} / {bytes(g.sub.total)}</span>{/if}
          {#if ends(g.sub.expire)}<span class:error-text={g.sub.expire * 1000 < Date.now()}>{g.sub.expire * 1000 < Date.now() ? tr('ended', 'закончилась') : tr('until', 'до')} {date(g.sub.expire)}</span>{/if}
          {#if g.sub.lastError}
            <span class="warn-text with-icon" role="img" aria-label={g.sub.lastError} title={g.sub.lastError}><Icon name="alert" size={14} /><span class="wide-only">{tr('not updated', 'не обновилась')}</span></span>
          {:else}
            <span>{ago(g.sub.lastUpdate)}</span>
          {/if}
        {/if}
      </div>
      {#if g.sub}
        <button class="icon" class:spinning={refreshing[g.sub.id]} disabled={refreshing[g.sub.id]} onclick={() => refreshSub(g.sub)} aria-label="{tr('Update the subscription', 'Обновить подписку')}: {name}" title={tr('Update the subscription', 'Обновить подписку')}><Icon name="refresh" /></button>
      {/if}
      <button class="icon" class:beating={g.items.some((s) => s.testing)} onclick={() => test(g.items.map((s) => s.id))} disabled={!g.items.length} aria-label="{tr('Test the delay', 'Проверить задержку')}: {name}" title={tr('Test the delay', 'Проверить задержку')}><Icon name="pulse" /></button>
    </header>
    {#if g.sub?.announce}<div class="small group-note">{g.sub.announce}</div>{/if}
    {#if open}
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
            <div class="server-main" title={s.address ? `${s.address}${s.port ? `:${s.port}` : ''}` : undefined}>
              <div class="server-name">{s.name}</div>
              <div class="server-sub muted small">{details(s)}</div>
            </div>
            <DelaySpark history={s.history} />
            <button class="delay {delayClass(s.delay)}" onclick={(e) => { e.stopPropagation(); test([s.id]); }} title={tr('Test the delay', 'Проверить задержку')}>
              {#if s.testing}
                <span class="shimmer" aria-label={tr('Testing', 'Проверяется')}></span>
              {:else}
                {#key s.delay}<span in:fade={m(T.mid)}>{delayText(s.delay)}</span>{/key}
              {/if}
            </button>
            <div class="menu-wrap">
              <button class="icon" aria-label="{tr('More', 'Ещё')}: {s.name}" aria-expanded={menuFor === s.id} onclick={(e) => { e.stopPropagation(); menuFor = menuFor === s.id ? '' : s.id; }}><Icon name="more" size={18} /></button>
              {#if menuFor === s.id}
                <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
                <div class="menu" in:scale={m(T.mid, spring, { start: 0.92 })} out:fade={m(T.fast)} onclick={(e) => { e.stopPropagation(); menuFor = ''; }}>
                  <button onclick={() => (renaming = { id: s.id, name: s.name })}>{tr('Rename', 'Переименовать')}</button>
                  {#if s.link}<button onclick={() => copyLink(s)}>{tr('Copy link', 'Скопировать ссылку')}</button>{/if}
                  <button onclick={() => openConfig(s)}>{tr('Config (JSON)', 'Конфиг (JSON)')}</button>
                  <button class="danger" onclick={() => remove(s)}>{tr('Delete', 'Удалить')}</button>
                </div>
              {/if}
            </div>
          </div>
        {:else}
          <div class="muted small pad">{g.sub?.lastError || countServers(0)}</div>
        {/each}
      </div>
    {/if}
  </section>
{:else}
  <div class="muted center pad">{tr('Nothing found', 'Ничего не найдено')}</div>
{/each}
</div>
{/if}

{#if showImport}
  <ImportModal onClose={() => (showImport = false)} onDone={() => Promise.all([loadServers(), loadSubs(), loadStatus()])} />
{/if}

{#if renaming}
  <Modal title={tr('Rename', 'Переименовать')} onClose={() => (renaming = null)}>
    <!-- svelte-ignore a11y_autofocus -->
    <input bind:value={renaming.name} aria-label={tr('Name', 'Название')} autofocus onkeydown={(e) => e.key === 'Enter' && renaming.name.trim() && saveName()} />
    {#snippet footer()}
      <div class="spacer"></div>
      <button onclick={() => (renaming = null)}>{tr('Cancel', 'Отмена')}</button>
      <button class="primary" disabled={!renaming.name.trim()} onclick={saveName}>{tr('Save', 'Сохранить')}</button>
    {/snippet}
  </Modal>
{/if}

{#if editing}
  <Modal title={editing.name} wide onClose={() => (editing = null)}>
    <JsonEditor bind:value={editing.json} rows={22} label={tr('Config (JSON)', 'Конфиг (JSON)')} />
    {#snippet footer()}
      <div class="spacer"></div>
      <button onclick={() => (editing = null)}>{tr('Cancel', 'Отмена')}</button>
      <button class="primary" onclick={saveConfig}>{tr('Save', 'Сохранить')}</button>
    {/snippet}
  </Modal>
{/if}
