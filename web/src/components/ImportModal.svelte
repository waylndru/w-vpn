<script>
  // Adding servers: a subscription address, share links or an Xray JSON
  // config. The server finds out which of them it got.
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { tr, countServers } from '../lib/i18n.svelte.js';
  import Modal from './Modal.svelte';

  let { onClose, onDone } = $props();

  let text = $state('');
  let name = $state('');
  let importing = $state(false);

  async function add() {
    importing = true;
    try {
      const r = await api.post('/api/import', { text, name: name.trim() });
      if (r.error) fail(new Error(tr('Added, but it could not be loaded: ', 'Добавлена, но не загрузилась: ') + r.error));
      else ok(tr('Added: ', 'Добавлено: ') + countServers(r.added));
      if (r.errors?.length) fail(new Error(`${tr('Skipped', 'Пропущено')}: ${r.errors.length}. ${r.errors[0]}`));
      onClose();
      await onDone?.();
    } catch (e) {
      fail(e);
    } finally {
      importing = false;
    }
  }
</script>

<Modal title={tr('Add servers', 'Добавить серверы')} {onClose}>
  <label>
    {tr('Subscription address, server links or an Xray config', 'Адрес подписки, ссылки на серверы или конфиг Xray')}
    <!-- svelte-ignore a11y_autofocus -->
    <textarea rows="7" spellcheck="false" autofocus bind:value={text}></textarea>
  </label>
  <label>
    {tr('Name (optional)', 'Название (необязательно)')}
    <input bind:value={name} />
  </label>
  {#snippet footer()}
    <div class="spacer"></div>
    <button onclick={onClose}>{tr('Cancel', 'Отмена')}</button>
    <button class="primary" disabled={!text.trim() || importing} onclick={add}>{importing ? tr('Adding…', 'Добавляется…') : tr('Add', 'Добавить')}</button>
  {/snippet}
</Modal>
