<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { ask } from '../lib/confirm.svelte.js';
  import { bytes, date, ago, subName, ends } from '../lib/format.js';
  import { tr, countServers } from '../lib/i18n.svelte.js';
  import Modal from '../components/Modal.svelte';
  import Icon from '../components/Icon.svelte';
  import ImportModal from '../components/ImportModal.svelte';

  let showImport = $state(false);
  let subs = $state(null);
  let form = $state(null); // {id, name, url, userAgent, autoUpdate, intervalHours}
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

  function openEdit(s) {
    form = { id: s.id, name: s.name, url: s.url, userAgent: s.userAgent || '', autoUpdate: s.autoUpdate, intervalHours: s.intervalHours || 0 };
  }

  async function save() {
    saving = true;
    try {
      await api.put(`/api/subscriptions/${form.id}`, { ...form, name: form.name.trim(), url: form.url.trim(), intervalHours: Number(form.intervalHours) || 0 });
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
      ok(`${subName(s)}: ${countServers(r.added)}`);
    } catch (e) {
      fail(e);
    } finally {
      refreshing[s.id] = false;
      load();
    }
  }

  async function remove(s) {
    const yes = await ask({
      title: tr('Delete the subscription?', 'Удалить подписку?'),
      text: tr(`${subName(s)} and its servers (${s.servers}).`, `${subName(s)} вместе с её серверами (${s.servers}).`),
      accept: tr('Delete', 'Удалить'),
      danger: true,
    });
    if (!yes) return;
    try {
      await api.del(`/api/subscriptions/${s.id}`);
    } catch (e) {
      fail(e);
    }
    load();
  }

  const expired = (s) => s.expire * 1000 < Date.now();
  const facts = (s) =>
    [
      countServers(s.servers),
      `${tr('updated', 'обновлена')} ${ago(s.lastUpdate)}`,
      s.autoUpdate ? tr(`every ${s.updateEvery} h`, `каждые ${s.updateEvery} ч`) : tr('by hand', 'вручную'),
      s.userAgent,
    ].filter(Boolean).join(' · ');
</script>

<div class="page-head">
  <h2>{tr('Subscriptions', 'Подписки')}</h2>
  <button class="primary" onclick={() => (showImport = true)}><Icon name="plus" />{tr('Add', 'Добавить')}</button>
</div>

{#each subs || [] as s (s.id)}
  {@const used = (s.upload || 0) + (s.download || 0)}
  <div class="card sub-card">
    <div class="sub-top">
      <div class="sub-head">
        <div class="sub-name">{subName(s)}</div>
        <div class="muted small">{facts(s)}</div>
      </div>
      <div class="sub-actions">
        {#if s.webPageUrl}<a class="button" href={s.webPageUrl} target="_blank" rel="noreferrer">{tr('Web page', 'Сайт')}</a>{/if}
        {#if s.supportUrl}<a class="button" href={s.supportUrl} target="_blank" rel="noreferrer">{tr('Support', 'Поддержка')}</a>{/if}
        <button disabled={refreshing[s.id]} onclick={() => refresh(s)}>{refreshing[s.id] ? tr('Updating…', 'Обновляется…') : tr('Update', 'Обновить')}</button>
        <button onclick={() => openEdit(s)}>{tr('Edit', 'Изменить')}</button>
        <button class="danger" onclick={() => remove(s)}>{tr('Delete', 'Удалить')}</button>
      </div>
    </div>
    {#if s.total}
      <div class="usage-bar wide"><span style="width:{Math.min(100, (used / s.total) * 100)}%"></span></div>
    {/if}
    {#if s.total || used || ends(s.expire)}
      <div class="sub-facts small">
        <span>{s.total ? `${bytes(used)} / ${bytes(s.total)}` : used ? `${tr('Used', 'Израсходовано')}: ${bytes(used)}` : ''}</span>
        {#if ends(s.expire)}<span class={expired(s) ? 'error-text' : 'muted'}>{expired(s) ? tr('ended', 'закончилась') : tr('until', 'до')} {date(s.expire)}</span>{/if}
      </div>
    {/if}
    {#if s.lastError}<div class="warn-text small sub-note">{s.lastError}</div>{/if}
    {#if s.announce}<div class="small sub-note">{s.announce}</div>{/if}
  </div>
{/each}

{#if subs && !subs.length}
  <div class="empty card">
    <h3>{tr('No subscriptions yet', 'Подписок пока нет')}</h3>
    <p class="muted">{tr('A subscription brings its servers and keeps them up to date.', 'Подписка приносит серверы и сама их обновляет.')}</p>
  </div>
{/if}

{#if form}
  <Modal title={tr('Subscription', 'Подписка')} onClose={() => (form = null)}>
    <label>{tr('Name', 'Название')} <input bind:value={form.name} /></label>
    <label>{tr('Address', 'Адрес')} <input bind:value={form.url} /></label>
    <label>
      {tr('User-Agent (empty: the one from Settings)', 'User-Agent (пусто: как в настройках)')}
      <input bind:value={form.userAgent} />
    </label>
    <label class="line">
      <span class="line-text">{tr('Update on its own', 'Обновлять автоматически')}</span>
      <input type="checkbox" class="switch" role="switch" bind:checked={form.autoUpdate} />
    </label>
    <label class="line">
      <span class="line-text">{tr('Hours between updates (0: as the subscription says)', 'Часов между обновлениями (0: как указано в подписке)')}</span>
      <input type="number" min="0" max="720" class="num" bind:value={form.intervalHours} disabled={!form.autoUpdate} />
    </label>
    {#snippet footer()}
      <div class="spacer"></div>
      <button onclick={() => (form = null)}>{tr('Cancel', 'Отмена')}</button>
      <button class="primary" disabled={!form.url.trim() || saving} onclick={save}>{tr('Save', 'Сохранить')}</button>
    {/snippet}
  </Modal>
{/if}

{#if showImport}
  <ImportModal onClose={() => (showImport = false)} onDone={load} />
{/if}
