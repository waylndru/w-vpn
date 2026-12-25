<script>
  import { onMount } from 'svelte';
  import { api, setUnauthorizedHandler } from './lib/api.js';
  import { toasts } from './lib/toast.svelte.js';
  import Login from './pages/Login.svelte';
  import Confirm from './components/Confirm.svelte';
  import ArrowField from './components/ArrowField.svelte';
  import { theme } from './lib/theme.svelte.js';
  import Servers from './pages/Servers.svelte';
  import Subscriptions from './pages/Subscriptions.svelte';
  import Routing from './pages/Routing.svelte';
  import Logs from './pages/Logs.svelte';
  import Settings from './pages/Settings.svelte';
  import { tr } from './lib/i18n.svelte.js';
  import { startStatus, stopStatus } from './lib/status.svelte.js';
  import { lens } from './lib/lens.js';
  import { fly, fade } from 'svelte/transition';
  import { flip } from 'svelte/animate';
  import { T, m, spring } from './lib/motion.js';

  const pages = $derived([
    { id: 'servers', label: tr('Servers', 'Серверы'), icon: 'M4 6h16M4 12h16M4 18h10', comp: Servers },
    { id: 'subscriptions', label: tr('Subscriptions', 'Подписки'), icon: 'M4 4h16v4H4zM4 10h16v4H4zM4 16h16v4H4z', comp: Subscriptions },
    { id: 'routing', label: tr('Routing', 'Маршруты'), icon: 'M4 12h5l4-6h7M9 12l4 6h7M17 3l3 3-3 3M17 15l3 3-3 3', comp: Routing },
    { id: 'logs', label: tr('Log', 'Журнал'), icon: 'M5 4h14v16H5zM8 8h8M8 12h8M8 16h5', comp: Logs },
    { id: 'settings', label: tr('Settings', 'Настройки'), icon: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 4.8a2.2 2.2 0 1 0 0.01 0zM9 14.8a2.2 2.2 0 1 0 0.01 0z', comp: Settings },
  ]);

  let me = $state(null);
  let page = $state(currentPage());

  function currentPage() {
    const id = location.hash.replace(/^#\/?/, '');
    return ['servers', 'subscriptions', 'routing', 'logs', 'settings'].includes(id) ? id : 'servers';
  }

  async function loadMe() {
    try {
      me = await api.get('/api/me');
    } catch {
      me = { authenticated: false };
    }
  }

  async function logout() {
    await api.post('/api/logout');
    me = { ...me, authenticated: false };
  }

  onMount(() => {
    setUnauthorizedHandler(() => {
      if (me) me = { ...me, authenticated: false };
    });
    loadMe();
    const onHash = () => (page = currentPage());
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  });

  const Current = $derived(pages.find((p) => p.id === page).comp);

  $effect(() => {
    if (me?.authenticated) startStatus();
    else stopStatus();
  });
</script>

{#key theme.current}
  <ArrowField mode={theme.current === 'light' ? 'weave' : 'flight'} />
{/key}

{#if me === null}
  <div class="center-screen"><div class="spinner"></div></div>
{:else if !me.authenticated}
  <Login version={me.version} onLogin={loadMe} />
{:else}
  <div class="shell">
    <aside class="sidebar">
      <div class="brand">
        <img class="logo" src="/favicon.svg" alt="" />
        <span class="brand-name">w-vpn</span>
      </div>
      <nav use:lens={{ key: page, selector: 'a.active' }}>
        <span class="lens" aria-hidden="true"></span>
        {#each pages as p}
          <a href={'#/' + p.id} class:active={page === p.id} aria-current={page === p.id ? 'page' : undefined}>
            <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d={p.icon} /></svg>
            <span>{p.label}</span>
          </a>
        {/each}
      </nav>
      <div class="sidebar-foot">
        <span class="muted small">{me.username} · {me.version}</span>
        <button class="link small" onclick={logout}>{tr('Sign out', 'Выйти')}</button>
      </div>
    </aside>
    {#key page}
      <main class="content page-enter">
        <Current onRenamed={(username) => (me = { ...me, username })} />
      </main>
    {/key}
  </div>
{/if}

<Confirm />

<div class="toasts">
  {#each toasts.list as t (t.id)}
    <div class="toast {t.kind}" role="status" in:fly={m(T.slow, spring, { y: 14 })} out:fade={m(T.mid)} animate:flip={m(T.reveal)}>{t.text}</div>
  {/each}
</div>
