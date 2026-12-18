<script>
  // Adding servers by hand: share links, an Xray JSON config, or a
  // subscription URL. Used on the servers page and on subscriptions.
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import Modal from './Modal.svelte';

  let { onClose, onDone } = $props();

  let text = $state('');
  let name = $state('');
  let importing = $state(false);

  async function add() {
    importing = true;
    try {
      const r = await api.post('/api/import', { text, name });
      if (r.error) {
        fail(new Error(`Subscription added, but the update failed: ${r.error}`));
      } else {
        ok(`Added ${r.added} server${r.added === 1 ? '' : 's'}`);
      }
      if (r.errors?.length) fail(new Error(`Skipped ${r.errors.length}: ${r.errors[0]}`));
      onClose();
      await onDone?.();
    } catch (e) {
      fail(e);
    } finally {
      importing = false;
    }
  }

  async function paste() {
    try {
      text = await navigator.clipboard.readText();
    } catch {
      fail(new Error('The browser blocked clipboard access; paste with Ctrl+V'));
    }
  }
</script>

<Modal title="Add keys" {onClose}>
  <p class="muted small">
    Paste one or more share links (vless://, vmess://, trojan://, ss://, hy2://), an Xray JSON config (a single config or an array, as Remnawave serves it), or a subscription URL.
  </p>
  <textarea class="mono" rows="10" spellcheck="false" bind:value={text} placeholder="vless://…&#10;&#123; &quot;outbounds&quot;: [ … ] &#125;"></textarea>
  <label class="mt">
    Name <span class="muted">(optional)</span>
    <input bind:value={name} placeholder="Taken from the link or config" />
  </label>
  {#snippet footer()}
    <button class="ghost" onclick={paste}>Paste from clipboard</button>
    <div class="spacer"></div>
    <button class="ghost" onclick={onClose}>Cancel</button>
    <button class="primary" disabled={!text.trim() || importing} onclick={add}>{importing ? 'Adding…' : 'Add'}</button>
  {/snippet}
</Modal>
