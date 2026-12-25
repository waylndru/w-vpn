<script>
  import Icon from './Icon.svelte';
  import { fade, scale } from 'svelte/transition';
  import { tr } from '../lib/i18n.svelte.js';
  import { T, m } from '../lib/motion.js';
  let { title, onClose, wide = false, children, footer } = $props();

  function onKey(e) {
    if (e.key === 'Escape') onClose();
  }

  // text selected in a field and let go outside ends in a click out here, too
  let pressed = false;
</script>

<svelte:window onkeydown={onKey} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="backdrop" onpointerdown={(e) => (pressed = e.target === e.currentTarget)} onclick={() => pressed && onClose()} transition:fade={m(T.fast)}>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="modal" class:wide role="dialog" aria-modal="true" aria-label={title} tabindex="-1" in:scale={m(T.fast, undefined, { start: 0.98 })} out:fade={m(T.fast)} onclick={(e) => e.stopPropagation()}>
    <header>
      <h3>{title}</h3>
      <button class="icon" onclick={onClose} aria-label={tr('Close', 'Закрыть')}><Icon name="close" size={18} /></button>
    </header>
    <div class="modal-body">
      {@render children()}
    </div>
    {#if footer}
      <footer>{@render footer()}</footer>
    {/if}
  </div>
</div>
