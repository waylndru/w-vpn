<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { bytes, date, ago } from '../lib/format.js';
  import Modal from '../components/Modal.svelte';
  import Icon from '../components/Icon.svelte';
  import ImportModal from '../components/ImportModal.svelte';

  let showImport = $state(false);

  let subs = $state([]);
  let form = $state(null); // {id?, name, url, userAgent, autoUpdate, intervalHours (null: automatic), panelHours}
  let saving = $state(false);
  let refreshing = $state({});

  async function load() {
    try {
      subs = (await api.get('/api/subscriptions')).subscriptions;
    } catch (e) {
      fail(e);
    }
  }
  onMount(load);

  function openNew() {
    form = { name: '', url: '', userAgent: '', autoUpdate: true, intervalHours: null };
  }
  function openEdit(s) {
    form = { id: s.id, name: s.name, url: s.url, userAgent: s.userAgent || '', autoUpdate: s.autoUpdate, intervalHours: s.intervalHours || null, panelHours: s.panelHours };
  }

  async function save() {
    saving = true;
    try {
      const body = { ...form, intervalHours: Number(form.intervalHours) || 0 };
      if (form.id) {
        await api.put(`/api/subscriptions/${form.id}`, body);
        ok('Saved');
      } else {
        const r = await api.post('/api/subscriptions', body);
        if (r.error) fail(new Error(`Added, but the update failed: ${r.error}`));
        else ok(`Added ${r.added} servers`);
      }
      form = null;
      load();
    } catch (e) {
      fail(e);
    } finally {
      saving = false;
    }
  }

  async function refresh(s) {
    refreshing[s.id] = true;
    try {
      const r = await api.post(`/api/subscriptions/${s.id}/refresh`);
      ok(`${s.name}: ${r.added} servers`);
    } catch (e) {
      fail(e);
    } finally {
      refreshing[s.id] = false;
      load();
    }
  }

  async function remove(s) {
    if (!confirm(`Delete ${s.name} and its ${s.servers} servers?`)) return;
    try {
      await api.del(`/api/subscriptions/${s.id}`);
      load();
    } catch (e) {
      fail(e);
    }
  }
</script>

<div class="page-head">
  <h2>Subscriptions</h2>
  <div class="row">
    <button class="ghost" onclick={() => (showImport = true)}><Icon name="plus" />Add keys</button>
    <button class="primary" onclick={openNew}><Icon name="plus" />Add subscription</button>
  </div>
</div>

{#each subs as s (s.id)}
  {@const used = (s.upload || 0) + (s.download || 0)}
  <div class="card sub-card">
    <div class="sub-top">
      <div>
        <div class="sub-name">{s.name || s.url}</div>
        <div class="muted small mono ellipsis">{s.url}</div>
      </div>
      <div class="sub-actions">
        <button class="ghost small" disabled={refreshing[s.id]} onclick={() => refresh(s)}>{refreshing[s.id] ? 'Updating…' : 'Update'}</button>
        <button class="ghost small" onclick={() => openEdit(s)}>Edit</button>
        <button class="ghost small danger" onclick={() => remove(s)}>Delete</button>
      </div>
    </div>
    <div class="sub-facts small">
      <span><span class="muted">Servers</span> {s.servers}</span>
      <span><span class="muted">Traffic</span> {bytes(used)}{s.total ? ` / ${bytes(s.total)}` : ''}</span>
      {#if s.expire}<span><span class="muted">Expires</span> {date(s.expire)}</span>{/if}
      <span><span class="muted">Updated</span> {ago(s.lastUpdate)}</span>
      <span><span class="muted">Auto-update</span> {s.autoUpdate ? `every ${s.updateEvery} h${s.intervalHours ? '' : s.panelHours ? ' (from the subscription)' : ' (default)'}` : 'off'}</span>
      {#if s.userAgent}<span><span class="muted">User-Agent</span> {s.userAgent}</span>{/if}
      {#if s.supportUrl}<a href={s.supportUrl} target="_blank" rel="noreferrer">Support</a>{/if}
      {#if s.webPageUrl}<a href={s.webPageUrl} target="_blank" rel="noreferrer">Web page</a>{/if}
    </div>
    {#if s.total}
      <div class="usage-bar wide"><span style="width:{Math.min(100, (used / s.total) * 100)}%"></span></div>
    {/if}
    {#if s.lastError}<div class="error-text small with-icon"><Icon name="alert" size={14} />{s.lastError}</div>{/if}
    {#if s.announce}<div class="banner info small">{s.announce}</div>{/if}
  </div>
{:else}
  <div class="empty card">
    <h3>No subscriptions</h3>
    <p class="muted">Remnawave subscriptions give you every server of your plan, kept up to date. Request headers (User-Agent, HWID) are set in Settings.</p>
  </div>
{/each}

{#if form}
  <Modal title={form.id ? 'Edit subscription' : 'Add subscription'} onClose={() => (form = null)}>
    <label>URL <input bind:value={form.url} placeholder="https://sub.example.com/…" /></label>
    <label>Name <input bind:value={form.name} placeholder="From the panel's profile title" /></label>
    <label>
      User-Agent override
      <input bind:value={form.userAgent} placeholder="Leave empty to use the one in Settings" />
    </label>
    <div class="row">
      <label class="check"><input type="checkbox" bind:checked={form.autoUpdate} /> Update automatically</label>
      <label class="inline">every <input type="number" min="1" max="168" bind:value={form.intervalHours} placeholder={form.panelHours || 12} class="num" /> hours</label>
    </div>
    <p class="muted small">Leave the hours empty to use the interval the subscription suggests (12 if it suggests none).</p>
    {#snippet footer()}
      <div class="spacer"></div>
      <button class="ghost" onclick={() => (form = null)}>Cancel</button>
      <button class="primary" disabled={!form.url || saving} onclick={save}>{saving ? 'Saving…' : 'Save'}</button>
    {/snippet}
  </Modal>
{/if}

{#if showImport}
  <ImportModal onClose={() => (showImport = false)} onDone={load} />
{/if}
