<script>
  import { onMount } from 'svelte';
  import { api, setUnauthorizedHandler } from './lib/api.js';
  import { toasts } from './lib/toast.svelte.js';
  import Login from './pages/Login.svelte';
  import ArrowField from './components/ArrowField.svelte';
  import { theme } from './lib/theme.svelte.js';
  import Servers from './pages/Servers.svelte';
  import Subscriptions from './pages/Subscriptions.svelte';
  import Routing from './pages/Routing.svelte';
  import Logs from './pages/Logs.svelte';
  import Settings from './pages/Settings.svelte';
  import { startStatus, stopStatus } from './lib/status.svelte.js';
  import { lens } from './lib/lens.js';
  import { fly, fade } from 'svelte/transition';
  import { flip } from 'svelte/animate';
  import { T, m, spring } from './lib/motion.js';

  const pages = [
    { id: 'servers', label: 'Servers', icon: 'M4 6h16M4 12h16M4 18h10', comp: Servers },
    { id: 'subscriptions', label: 'Subscriptions', icon: 'M4 4h16v4H4zM4 10h16v4H4zM4 16h16v4H4z', comp: Subscriptions },
    { id: 'routing', label: 'Routing', icon: 'M6 3v12M18 9v12M6 15a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM18 3a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM6 9c0 4 12 2 12 6', comp: Routing },
    { id: 'logs', label: 'Logs', icon: 'M5 4h14v16H5zM8 8h8M8 12h8M8 16h5', comp: Logs },
    { id: 'settings', label: 'Settings', icon: 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z', comp: Settings },
  ];

  let me = $state(null);
  let page = $state(currentPage());

  function currentPage() {
    const id = location.hash.replace(/^#\/?/, '');
    return pages.some((p) => p.id === id) ? id : 'servers';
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
        <span class="logo">W</span>
        <div>
          <div class="brand-name">w-vpn</div>
          <div class="brand-sub">Xray for MikroTik</div>
        </div>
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
        <button class="link small" onclick={logout}>Sign out</button>
      </div>
    </aside>
    {#key page}
      <main class="content page-enter">
        <Current />
      </main>
    {/key}
  </div>
{/if}

<div class="toasts">
  {#each toasts.list as t (t.id)}
    <div class="toast {t.kind}" role="status" in:fly={m(T.slow, spring, { y: 14 })} out:fade={m(T.mid)} animate:flip={m(T.reveal)}>{t.text}</div>
  {/each}
</div>
