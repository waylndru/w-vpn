<script>
  // Stroke icons drawn on the same 24px grid as the sidebar, so every glyph
  // shares one weight and baseline whatever font the system has.
  let { name, size = 16, label = '' } = $props();

  const paths = {
    chevron: 'M6 9l6 6 6-6',
    more: 'M5 12h.01M12 12h.01M19 12h.01',
    alert: 'M12 3l9.5 16.5h-19zM12 10v4M12 17h.01',
    down: 'M12 5v14M6 13l6 6 6-6',
    up: 'M12 19V5M6 11l6-6 6 6',
    plus: 'M12 5v14M5 12h14',
    close: 'M6 6l12 12M18 6L6 18',
    pulse: 'M3 12h4l2.5-6 5 12 2.5-6h4',
    refresh: 'M20 11a8 8 0 0 0-14.3-4.9L4 8M4 4v4h4M4 13a8 8 0 0 0 14.3 4.9L20 16M20 20v-4h-4',
  };
</script>

<svg
  class="icon-svg"
  viewBox="0 0 24 24"
  width={size}
  height={size}
  fill="none"
  stroke="currentColor"
  stroke-width={name === 'more' ? 3 : 2}
  stroke-linecap="round"
  stroke-linejoin="round"
  role={label ? 'img' : undefined}
  aria-label={label || undefined}
  aria-hidden={label ? undefined : 'true'}><path d={paths[name]} /></svg>
