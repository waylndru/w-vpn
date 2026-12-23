<script>
  import { api } from '../lib/api.js';
  import { tr } from '../lib/i18n.svelte.js';

  let { version, onLogin } = $props();
  let username = $state('admin');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(e) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      await api.post('/api/login', { username, password });
      onLogin();
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<div class="center-screen">
  <form class="card login" onsubmit={submit}>
    <div class="brand big">
      <img class="logo" src="/favicon.svg" alt="" />
      <span class="brand-name">w-vpn</span>
    </div>
    <label>
      {tr('Username', 'Имя')}
      <input bind:value={username} autocomplete="username" required />
    </label>
    <label>
      {tr('Password', 'Пароль')}
      <!-- svelte-ignore a11y_autofocus -->
      <input type="password" bind:value={password} autocomplete="current-password" autofocus required />
    </label>
    {#if error}<div class="error-text">{error}</div>{/if}
    <button class="primary wide" disabled={busy}>{busy ? tr('Signing in…', 'Вход…') : tr('Sign in', 'Войти')}</button>
    <div class="muted small center">{version}</div>
  </form>
</div>
