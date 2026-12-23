<script>
  import Modal from './Modal.svelte';
  import { question } from '../lib/confirm.svelte.js';
  import { tr } from '../lib/i18n.svelte.js';

  const q = $derived(question.open);
</script>

{#if q}
  <Modal title={q.title} onClose={() => q.done(false)}>
    <p class="plain">{q.text}</p>
    {#snippet footer()}
      <div class="spacer"></div>
      <button onclick={() => q.done(false)}>{tr('Cancel', 'Отмена')}</button>
      <button class="primary" class:danger={q.danger} onclick={() => q.done(true)}>{q.accept}</button>
    {/snippet}
  </Modal>
{/if}
