<script>
  // A line of the settings with a switch at its right end.
  let { checked = $bindable(), title, hint = '', onchange = undefined } = $props();
</script>

<label class="line">
  <span class="line-text">{title}{#if hint}<span class="muted small">{hint}</span>{/if}</span>
  <input type="checkbox" class="switch" role="switch" bind:checked {onchange} />
</label>
