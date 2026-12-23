<script>
  // Two to four choices side by side, one of them on.
  let { options, value, onpick, label, disabled = false } = $props();
</script>

<div class="seg" role="radiogroup" aria-label={label}>
  {#each options as [id, text] (id)}
    <button type="button" role="radio" aria-checked={value === id} class:on={value === id} {disabled} onclick={() => value !== id && onpick(id)}>{text}</button>
  {/each}
</div>
