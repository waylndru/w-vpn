// The page's language: English or Russian. Every text stands where it is used
// as a pair, tr('Save', 'Сохранить'), the same way as in the Windows app.
// Kept in this browser only; '' follows the browser's own language.
const KEY = 'wvpn-lang';

function read() {
  try {
    const v = localStorage.getItem(KEY);
    return v === 'en' || v === 'ru' ? v : '';
  } catch {
    return '';
  }
}

const resolve = (choice) => choice || (navigator.language?.toLowerCase().startsWith('ru') ? 'ru' : 'en');

const first = read();
export const lang = $state({ choice: first, current: resolve(first) });
document.documentElement.lang = lang.current;

export function setLang(choice) {
  lang.choice = choice;
  lang.current = resolve(choice);
  document.documentElement.lang = lang.current;
  try {
    if (choice) localStorage.setItem(KEY, choice);
    else localStorage.removeItem(KEY);
  } catch {}
}

export const tr = (en, ru) => (lang.current === 'ru' ? ru : en);

// for dates and times
export const locale = () => (lang.current === 'ru' ? 'ru-RU' : 'en-GB');

export function countServers(n) {
  if (lang.current !== 'ru') return n === 1 ? '1 server' : `${n} servers`;
  const d = n % 10;
  const h = n % 100;
  return `${n} ${d === 1 && h !== 11 ? 'сервер' : d >= 2 && d <= 4 && (h < 12 || h > 14) ? 'сервера' : 'серверов'}`;
}
