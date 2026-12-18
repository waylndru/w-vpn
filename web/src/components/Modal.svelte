<script>
  import Icon from './Icon.svelte';
  let { title, onClose, wide = false, children, footer } = $props();

  function onKey(e) {
    if (e.key === 'Escape') onClose();
  }
</script>

<svelte:window onkeydown={onKey} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="backdrop" onclick={onClose}>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="modal" class:wide onclick={(e) => e.stopPropagation()}>
    <header>
      <h3>{title}</h3>
      <button class="icon" onclick={onClose} aria-label="Close"><Icon name="close" size={18} /></button>
    </header>
    <div class="modal-body">
      {@render children()}
    </div>
    {#if footer}
      <footer>{@render footer()}</footer>
    {/if}
  </div>
</div>
