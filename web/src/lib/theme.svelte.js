// The look: light (white, clear glass, woven arrows) or dark (navy, rising
// arrows). choice '' follows the system. Kept in this browser only;
// index.html applies it before the first paint.
const dark = matchMedia('(prefers-color-scheme: dark)');

function read() {
  try {
    const v = localStorage.getItem('wvpn-theme');
    return v === 'light' || v === 'dark' ? v : '';
  } catch {
    return '';
  }
}

const resolve = (choice) => choice || (dark.matches ? 'dark' : 'light');

const first = read();
export const theme = $state({ choice: first, current: resolve(first) });

function apply() {
  theme.current = resolve(theme.choice);
  document.documentElement.dataset.theme = theme.current;
  document.querySelector('meta[name=theme-color]')?.setAttribute('content', theme.current === 'dark' ? '#060d1a' : '#f6f9fe');
}
dark.addEventListener('change', apply);

export function setTheme(choice) {
  theme.choice = choice;
  apply();
  try {
    if (choice) localStorage.setItem('wvpn-theme', choice);
    else localStorage.removeItem('wvpn-theme');
  } catch {}
}
