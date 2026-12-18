<script>
  import { api } from '../lib/api.js';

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
      <span class="logo">W</span>
      <div>
        <div class="brand-name">w-vpn</div>
        <div class="brand-sub">Xray for MikroTik</div>
      </div>
    </div>
    <label>
      Username
      <input bind:value={username} autocomplete="username" required />
    </label>
    <label>
      Password
      <!-- svelte-ignore a11y_autofocus -->
      <input type="password" bind:value={password} autocomplete="current-password" autofocus required />
    </label>
    {#if error}<div class="error-text">{error}</div>{/if}
    <button class="primary wide" disabled={busy}>{busy ? 'Signing in…' : 'Sign in'}</button>
    <div class="muted small center">{version}</div>
  </form>
</div>
