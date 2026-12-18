<script>
  import Icon from './Icon.svelte';
  // A plain textarea for JSON with validation and formatting. Tabs indent
  // instead of leaving the field.
  let { value = $bindable(''), rows = 18, readonly = false } = $props();

  const error = $derived.by(() => {
    if (!value.trim()) return '';
    try {
      JSON.parse(value);
      return '';
    } catch (e) {
      return e.message;
    }
  });

  function format() {
    try {
      value = JSON.stringify(JSON.parse(value), null, 2);
    } catch {}
  }

  function onKey(e) {
    if (e.key === 'Tab' && !readonly) {
      e.preventDefault();
      const el = e.target;
      const { selectionStart: s, selectionEnd: end } = el;
      value = value.slice(0, s) + '  ' + value.slice(end);
      requestAnimationFrame(() => (el.selectionStart = el.selectionEnd = s + 2));
    }
  }
</script>

<div class="json-editor">
  <textarea class="mono" spellcheck="false" {rows} {readonly} bind:value onkeydown={onKey}></textarea>
  <div class="json-bar">
    {#if error}
      <span class="error-text small with-icon"><Icon name="alert" size={14} />{error}</span>
    {:else if value.trim()}
      <span class="ok-text small">✓ valid JSON</span>
    {/if}
    {#if !readonly}
      <button class="ghost small" type="button" onclick={format} disabled={!!error}>Format</button>
    {/if}
  </div>
</div>
