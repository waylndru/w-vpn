// The look: light (white, clear glass, woven arrows) or dark (navy, rising
// arrows). Kept in this browser only; index.html applies it before the first
// paint.
export const theme = $state({ current: document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light' });

export function setTheme(t) {
  theme.current = t;
  document.documentElement.dataset.theme = t;
  document.querySelector('meta[name=theme-color]')?.setAttribute('content', t === 'dark' ? '#060d1a' : '#f6f9fe');
  try {
    localStorage.setItem('wvpn-theme', t);
  } catch {}
}
