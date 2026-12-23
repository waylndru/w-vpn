<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { date } from '../lib/format.js';
  import { tr } from '../lib/i18n.svelte.js';

  let { onSwitched = () => {} } = $props();
  const OTHER = 'other';

  let core = $state(null);
  let pick = $state('');
  let typed = $state('');
  let busy = $state(false);
  let checking = $state(false);
  let error = $state('');

  const target = $derived(pick === OTHER ? typed.trim() : pick);

  function take(c) {
    core = c;
    pick = c.current || '';
  }

  async function load() {
    try {
      take(await api.get('/api/core'));
    } catch (e) {
      fail(e);
    }
  }
  onMount(load);

  async function check() {
    checking = true;
    try {
      take(await api.post('/api/core/check'));
      if (!core.updateAvailable && !core.checkError) ok(tr('Xray is up to date', 'Новее версии нет'));
    } catch (e) {
      fail(e);
    } finally {
      checking = false;
    }
  }

  async function install() {
    busy = true;
    error = '';
    try {
      take(await api.post('/api/core/install', { version: target }));
      ok(`Xray ${core.current}`);
      typed = '';
      onSwitched();
    } catch (e) {
      error = e.message;
      load();
    } finally {
      busy = false;
    }
  }

  const note = $derived(
    busy ? tr('Downloading and testing; on a router this can take a minute.', 'Скачивается и проверяется, на роутере это может занять минуту.')
    : core?.checkError ? tr('GitHub does not answer: ', 'GitHub не отвечает: ') + core.checkError
    : core?.updateAvailable ? tr(`${core.newest} is out`, `Вышла ${core.newest}`)
    : '',
  );
</script>

<section class="card">
  <h3>{tr('Xray version', 'Версия Xray')}</h3>
  <p class="muted small">{tr('The new version is tried with the current config first. The VPN restarts.', 'Новая версия сначала проверяется на текущем конфиге. VPN перезапустится.')}</p>
  {#if core}
    <div class="core-row">
      <select bind:value={pick} disabled={busy} aria-label={tr('Xray version', 'Версия Xray')}>
        {#if !core.current}<option value="">—</option>{/if}
        {#each core.versions || [] as v}
          <option value={v.version}>
            {v.version}{v.current ? tr(' · running', ' · работает') : v.local ? tr(' · downloaded', ' · скачана') : ''}{v.prerelease ? tr(' · pre-release', ' · предварительная') : ''}{v.published ? ' · ' + date(v.published) : ''}
          </option>
        {/each}
        <option value={OTHER}>{tr('Another version…', 'Другая версия…')}</option>
      </select>
      {#if pick === OTHER}<input class="mono" bind:value={typed} placeholder="v26.11.9" aria-label={tr('Another version', 'Другая версия')} disabled={busy} />{/if}
      <button disabled={busy || !target || target === core.current} onclick={install}>{busy ? tr('Switching…', 'Меняется…') : tr('Switch', 'Сменить')}</button>
      <button disabled={checking || busy} onclick={check}>{checking ? tr('Checking…', 'Проверяется…') : tr('Check for updates', 'Проверить обновления')}</button>
    </div>
    {#if note}<p class="muted small mt">{note}</p>{/if}
    {#if error}<p class="error-text small mt">{error}</p>{/if}
  {/if}
</section>

<style>
  .core-row { display: flex; gap: 8px; flex-wrap: wrap; }
  .core-row select, .core-row input { flex: 1 1 200px; width: auto; min-width: 0; }
</style>
