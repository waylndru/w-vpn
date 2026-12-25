import { tr, locale, lang } from './i18n.svelte.js';

export function bytes(n) {
  const units = lang.current === 'ru' ? ['Б', 'КБ', 'МБ', 'ГБ', 'ТБ'] : ['B', 'KB', 'MB', 'GB', 'TB'];
  if (!n || n < 0) return `0 ${units[0]}`;
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return `${n >= 100 || i === 0 ? n.toFixed(0) : n.toFixed(1)} ${units[i]}`;
}

// network speed in bits is what people compare with their plan
export function speed(n) {
  const bits = (n || 0) * 8;
  if (bits >= 1e9) return `${(bits / 1e9).toFixed(2)} ${tr('Gbit/s', 'Гбит/с')}`;
  if (bits >= 1e6) return `${(bits / 1e6).toFixed(1)} ${tr('Mbit/s', 'Мбит/с')}`;
  return `${(bits / 1e3).toFixed(0)} ${tr('kbit/s', 'кбит/с')}`;
}

export function ago(unix) {
  if (!unix) return tr('never', 'никогда');
  const s = Math.max(0, Math.floor(Date.now() / 1000 - unix));
  if (s < 60) return tr('just now', 'только что');
  if (s < 3600) return `${Math.floor(s / 60)} ${tr('min ago', 'мин назад')}`;
  if (s < 86400) return `${Math.floor(s / 3600)} ${tr('h ago', 'ч назад')}`;
  return `${Math.floor(s / 86400)} ${tr('d ago', 'дн назад')}`;
}

export function duration(sinceUnix) {
  if (!sinceUnix) return '';
  const s = Math.max(0, Math.floor(Date.now() / 1000 - sinceUnix));
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  if (d) return tr(`${d}d ${h}h`, `${d} д ${h} ч`);
  return [h, Math.floor((s % 3600) / 60), s % 60].map((x) => String(x).padStart(2, '0')).join(':');
}

export function date(unix) {
  if (!unix) return '';
  return new Date(unix * 1000).toLocaleDateString(locale(), { year: 'numeric', month: 'short', day: 'numeric' });
}

export function time(unix) {
  if (!unix) return '';
  const d = new Date(unix * 1000);
  const sameDay = d.toDateString() === new Date().toDateString();
  return sameDay
    ? d.toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit' })
    : d.toLocaleString(locale(), { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
}

export function delayClass(d) {
  if (!d) return 'muted';
  if (d < 0) return 'bad';
  if (d < 300) return 'good';
  if (d < 800) return 'warn';
  return 'bad';
}

export function delayText(d) {
  if (!d) return '—';
  if (d < 0) return tr('no answer', 'нет ответа');
  return `${d} ${tr('ms', 'мс')}`;
}

// a subscription without a name goes by its host
export function subName(s) {
  if (s.name) return s.name;
  try {
    return new URL(s.url).host;
  } catch {
    return s.url;
  }
}

// Whether a subscription ends at all. The number is the panel's own: none, one
// below zero and one beyond the year 9999 (milliseconds, "never") mean no end.
export const ends = (expire) => expire > 0 && expire <= 253402300799;
