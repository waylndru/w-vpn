<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { ago, date } from '../lib/format.js';

  let { onSwitched = () => {} } = $props();

  let core = $state(null);
  let pick = $state('');
  let manual = $state('');
  let busy = $state(false);
  let checking = $state(false);
  let error = $state('');

  const target = $derived(manual.trim() || pick);

  async function load() {
    try {
      core = await api.get('/api/core');
      if (!pick || pick === core.current) pick = core.updateAvailable ? core.newest : '';
    } catch (e) {
      fail(e);
    }
  }
  onMount(load);

  async function check() {
    checking = true;
    try {
      core = await api.post('/api/core/check');
      ok(core.updateAvailable ? `Update available: ${core.newest}` : 'Xray is up to date');
    } catch (e) {
      fail(e);
    } finally {
      checking = false;
    }
  }

  async function install() {
    const v = target;
    if (!v) return;
    busy = true;
    error = '';
    try {
      core = await api.post('/api/core/install', { version: v });
      ok(`Xray switched to ${core.current}`);
      pick = '';
      manual = '';
      onSwitched();
    } catch (e) {
      error = e.message;
      fail(e);
      load();
    } finally {
      busy = false;
    }
  }
</script>

<section class="card">
  <div class="section-head">
    <h3>Xray core</h3>
    {#if core?.updateAvailable}
      <span class="chip accent">Update available: {core.newest}</span>
    {/if}
  </div>
  {#if core}
    <p class="muted small">
      Running <b class="mono">{core.current || 'unknown'}</b>. The chosen version and the one before it are kept on the
      router's disk. The new version first has to accept the current config, then Xray restarts with it.
    </p>
    <div class="grid2">
      <label>
        Version
        <select bind:value={pick} disabled={busy || !!manual.trim()}>
          <option value="">Choose…</option>
          {#each core.versions as v}
            <option value={v.version} disabled={v.current}>
              {v.version}{v.current ? ' · running' : ''}{v.prerelease ? ' · pre-release' : ''}{v.local && !v.current ? ' · on the router' : ''}{v.published ? ' · ' + date(v.published) : ''}
            </option>
          {/each}
        </select>
      </label>
      <label>
        Or type a version
        <input class="mono" bind:value={manual} placeholder="v26.11.9" disabled={busy} />
      </label>
    </div>
    <div class="row mt">
      <button class="ghost" disabled={busy || !target || target === core.current} onclick={install}>
        {busy ? 'Switching…' : target ? `Switch to ${target.startsWith('v') ? target : 'v' + target}` : 'Switch'}
      </button>
      <button class="ghost" disabled={checking || busy} onclick={check}>{checking ? 'Checking…' : 'Check for updates'}</button>
      {#if core.checkedAt}<span class="muted small">checked {ago(core.checkedAt)}</span>{/if}
    </div>
    {#if busy}
      <p class="muted small mt">Downloading and testing; on a router this can take a minute.</p>
    {/if}
    {#if error}
      <div class="banner warn">{error}</div>
    {:else if core.checkError}
      <p class="muted small mt warn-text">Could not reach GitHub: {core.checkError}</p>
    {/if}
  {:else}
    <p class="muted small">Loading…</p>
  {/if}
</section>
