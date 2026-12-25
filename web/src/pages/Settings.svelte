<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { ask } from '../lib/confirm.svelte.js';
  import { bytes, ago } from '../lib/format.js';
  import { copyText } from '../lib/clipboard.js';
  import { putSettings } from '../lib/settings.js';
  import { tr, lang, setLang } from '../lib/i18n.svelte.js';
  import { theme, setTheme } from '../lib/theme.svelte.js';
  import Modal from '../components/Modal.svelte';
  import JsonEditor from '../components/JsonEditor.svelte';
  import XrayCore from '../components/XrayCore.svelte';
  import Switch from '../components/Switch.svelte';

  let { onRenamed = () => {} } = $props();

  let s = $state(null); // what the page shows
  let saved = $state(null); // what is in force
  let system = $state(null);
  let saving = $state(false);
  let geoBusy = $state(false);
  let pw = $state({ username: '', current: '', password: '', confirm: '' });
  let effective = $state(null);
  let restoreInput = $state(null);

  const uaPresets = [
    ['w-vpn', ''],
    ['Happ', 'Happ/3.6.0'],
    ['v2rayNG', 'v2rayNG/1.10.20'],
    ['Streisand', 'Streisand/1.6.40'],
  ];

  // the fields written by hand; routing and DNS rules belong to another page
  const fields = ['dnsPort', 'proxyPort', 'mtu', 'testUrl', 'testTimeout', 'autoTestMinutes', 'userAgent', 'deviceModel', 'deviceOs', 'osVersion', 'geoipUrl', 'geositeUrl'];
  const changed = $derived(s && saved ? fields.filter((k) => s[k] !== saved[k]) : []);

  async function load() {
    try {
      [s, system] = await Promise.all([api.get('/api/settings'), api.get('/api/system')]);
      saved = { ...s };
    } catch (e) {
      fail(e);
    }
  }
  onMount(load);

  // an emptied number goes as 0: the server says what it may be
  const clean = (k) => (typeof saved[k] === 'number' ? Math.trunc(s[k]) || 0 : s[k].trim());

  async function store(keys) {
    const shown = Object.fromEntries(keys.map((k) => [k, s[k]]));
    const part = Object.fromEntries(keys.map((k) => [k, clean(k)]));
    await putSettings(part);
    Object.assign(saved, part);
    // what was typed meanwhile stays, not saved yet
    for (const k of keys) if (s[k] === shown[k]) s[k] = part[k];
  }

  async function save() {
    saving = true;
    try {
      await store(changed);
      ok(tr('Saved', 'Сохранено'));
    } catch (e) {
      fail(e);
    } finally {
      saving = false;
    }
  }

  // a switch works at once, and goes back if it could not be saved; flipped
  // again meanwhile, it waits for the last of its saves
  const flips = {};
  async function flip(key) {
    const n = (flips[key] = (flips[key] || 0) + 1);
    const value = s[key];
    try {
      await putSettings({ [key]: value });
      saved[key] = value;
    } catch (e) {
      fail(e);
    }
    if (flips[key] === n) s[key] = saved[key];
  }

  async function updateGeo() {
    geoBusy = true;
    try {
      const urls = changed.filter((k) => k === 'geoipUrl' || k === 'geositeUrl');
      if (urls.length) await store(urls);
      const r = await api.post('/api/geo/update');
      ok(r.changed ? tr('Geo files updated', 'Geo-файлы обновлены') : tr('The geo files are up to date', 'Geo-файлы уже свежие'));
      system = await api.get('/api/system');
    } catch (e) {
      fail(e);
    } finally {
      geoBusy = false;
    }
  }

  const geoRows = $derived([
    ...Object.entries(system?.geo ?? {}).map(([file, f]) => ({ file, from: tr('common', 'общий'), size: f.size, modified: f.modified })),
    ...(system?.geoBrought ?? []).map((f) => ({ file: f.file, from: [f.from?.join(', '), f.host].filter(Boolean).join(' · '), size: f.size, modified: f.modified })),
  ]);

  async function changePassword() {
    if (pw.password !== pw.confirm) return fail(new Error(tr('The new passwords do not match', 'Новые пароли не совпадают')));
    const name = pw.username.trim();
    try {
      await api.post('/api/password', { username: name, current: pw.current, password: pw.password });
      ok(tr('Password changed', 'Пароль изменён'));
      if (name) onRenamed(name);
      pw = { username: '', current: '', password: '', confirm: '' };
    } catch (e) {
      fail(e);
    }
  }

  async function showEffective() {
    try {
      effective = JSON.stringify(await api.get('/api/config'), null, 2);
    } catch (e) {
      fail(e);
    }
  }

  async function restore(e) {
    const file = e.target.files[0];
    e.target.value = '';
    if (!file) return;
    try {
      const data = JSON.parse(await file.text());
      const yes = await ask({
        title: tr('Restore from this file?', 'Восстановить из этого файла?'),
        text: tr('It replaces all servers, subscriptions and settings. The HWID of this device stays. If the file is from the other kind of device (a router or a PC), the connection settings and the name of this device stay too.', 'Он заменит все серверы, подписки и настройки. HWID этого устройства останется. Если файл с устройства другого типа (роутер или компьютер), останутся и настройки подключения, и имя этого устройства.'),
        accept: tr('Restore', 'Восстановить'),
        danger: true,
      });
      if (!yes) return;
      await api.post('/api/restore', data);
      ok(tr('Restored', 'Восстановлено'));
      load();
    } catch (err) {
      fail(err);
    }
  }

  async function signOut() {
    try {
      await api.post('/api/logout');
    } catch {}
    location.reload();
  }
</script>

<div class="page-head">
  <h2>{tr('Settings', 'Настройки')}</h2>
  {#if changed.length}
    <div class="row">
      <button onclick={() => Object.assign(s, saved)}>{tr('Cancel', 'Отмена')}</button>
      <button class="primary" disabled={saving} onclick={save}>{tr('Save', 'Сохранить')}</button>
    </div>
  {/if}
</div>

{#if s}
  <section class="card">
    <h3>{tr('Local network', 'Локальная сеть')}</h3>
    <Switch bind:checked={s.dnsEnabled} onchange={() => flip('dnsEnabled')} title={tr('DNS server', 'DNS-сервер')}
      hint={tr("Answers the network's DNS requests through Xray. Off: the router resolves names as before.", 'Отвечает на DNS-запросы сети через Xray. Выключен: роутер определяет адреса как раньше.')} />
    {#if s.dnsEnabled}
      <label class="line"><span class="line-text">{tr('DNS port', 'Порт DNS')}</span><input type="number" class="num" bind:value={s.dnsPort} /></label>
    {/if}
    <Switch bind:checked={s.proxyEnabled} onchange={() => flip('proxyEnabled')} title={tr('SOCKS5 and HTTP proxy', 'Прокси SOCKS5 и HTTP')}
      hint={tr('For devices and apps that use the VPN without changes to the routes of the router.', 'Для устройств и программ, которым нужен VPN без изменения маршрутов на роутере.')} />
    {#if s.proxyEnabled}
      <label class="line"><span class="line-text">{tr('Proxy port', 'Порт прокси')}</span><input type="number" class="num" bind:value={s.proxyPort} /></label>
    {/if}
    <label class="line"><span class="line-text">{tr('MTU of the tunnel', 'MTU туннеля')}</span><input type="number" class="num" bind:value={s.mtu} /></label>
  </section>

  <section class="card">
    <h3>{tr('Interface', 'Интерфейс')}</h3>
    <label class="line">
      <span class="line-text">{tr('Theme', 'Тема')}</span>
      <select class="pick" value={theme.choice} onchange={(e) => setTheme(e.currentTarget.value)}>
        <option value="">{tr('As the system', 'Как в системе')}</option>
        <option value="dark">{tr('Dark', 'Тёмная')}</option>
        <option value="light">{tr('Light', 'Светлая')}</option>
      </select>
    </label>
    <label class="line">
      <span class="line-text">{tr('Language', 'Язык')}</span>
      <select class="pick" value={lang.choice} onchange={(e) => setLang(e.currentTarget.value)}>
        <option value="">{tr('As the browser', 'Как в браузере')}</option>
        <option value="en">English</option>
        <option value="ru">Русский</option>
      </select>
    </label>
  </section>

  <section class="card">
    <h3>{tr('Delay tests', 'Проверка задержки')}</h3>
    <Switch bind:checked={s.autoTest} onchange={() => flip('autoTest')} title={tr('Test the servers in the background', 'Проверять серверы в фоне')}
      hint={tr('One at a time; the VPN keeps running, the tests take some CPU.', 'По одному. VPN при этом работает, проверки занимают процессор.')} />
    {#if s.autoTest}
      <label class="line"><span class="line-text">{tr('Minutes between tests', 'Минут между проверками')}</span><input type="number" min="1" max="1440" class="num" bind:value={s.autoTestMinutes} /></label>
    {/if}
    <label class="line"><span class="line-text">{tr('Seconds to wait for an answer', 'Сколько секунд ждать ответа')}</span><input type="number" min="1" class="num" bind:value={s.testTimeout} /></label>
    <label class="field">{tr('Address to open', 'Какой адрес открывать')} <input bind:value={s.testUrl} /></label>
  </section>

  <section class="card">
    <h3>{tr('Subscription requests', 'Запросы подписок')}</h3>
    <p class="muted small">{tr('The panel chooses the format by User-Agent and counts devices by HWID.', 'По User-Agent панель выбирает формат ответа, по HWID считает устройства.')}</p>
    <label class="field">User-Agent <input bind:value={s.userAgent} /></label>
    <div class="presets">
      {#each uaPresets as [label, value]}
        <button class="small" onclick={() => (s.userAgent = value || system?.ownUserAgent || `w-vpn-mikrotik/${system?.version || 'dev'}`)}>{label}</button>
      {/each}
    </div>
    <Switch bind:checked={s.sendHwid} onchange={() => flip('sendHwid')} title={tr('Send the HWID', 'Отправлять HWID')} />
    {#if s.sendHwid}
      <div class="grid2">
        <div class="field"><label for="hwid">HWID</label><span class="row tight"><input id="hwid" value={s.hwid} readonly /><button onclick={() => copyText(s.hwid).then(() => ok(tr('Copied', 'Скопировано')), fail)}>{tr('Copy', 'Скопировать')}</button></span></div>
        <label class="field">{tr('Device model', 'Модель устройства')} <input bind:value={s.deviceModel} /></label>
        <label class="field">{tr('System', 'Система')} <input bind:value={s.deviceOs} /></label>
        <label class="field">{tr('System version', 'Версия системы')} <input bind:value={s.osVersion} /></label>
      </div>
    {/if}
  </section>

  <section class="card">
    <div class="section-head">
      <div>
        <h3>{tr('Geo files', 'Geo-файлы')}</h3>
        <p class="muted small">{tr('Lists of sites and addresses by country for the rules.', 'Списки сайтов и адресов по странам для правил.')}</p>
      </div>
      <button disabled={geoBusy} onclick={updateGeo}>{geoBusy ? tr('Downloading…', 'Скачиваются…') : tr('Update now', 'Обновить')}</button>
    </div>
    {#each geoRows as f}
      <div class="geo-row">
        <div>{f.file}<div class="muted small">{f.from}</div></div>
        <span class="muted small">{f.size ? `${bytes(f.size)} · ${ago(f.modified)}` : tr('comes when the server is used', 'загрузится, когда понадобится')}</span>
      </div>
    {/each}
    <label class="field">{tr('Address of geoip.dat', 'Адрес geoip.dat')} <input bind:value={s.geoipUrl} /></label>
    <label class="field">{tr('Address of geosite.dat', 'Адрес geosite.dat')} <input bind:value={s.geositeUrl} /></label>
  </section>

  <XrayCore onSwitched={async () => (system = await api.get('/api/system'))} />

  <section class="card">
    <h3>{tr('Log', 'Журнал')}</h3>
    <p class="muted small">{tr('Kept in memory only, the newest 3000 lines: nothing is written to the disk. A restart clears it.', 'Хранится только в памяти, последние 3000 строк: на диск ничего не пишется. После перезапуска начинается заново.')}</p>
    <label class="line">
      <span class="line-text">{tr('Log level', 'Уровень логирования')}</span>
      <select class="pick" bind:value={s.logLevel} onchange={() => flip('logLevel')}>
        {#each ['debug', 'info', 'warning', 'error', 'none'] as l}<option value={l}>{l}</option>{/each}
      </select>
    </label>
    <Switch bind:checked={s.accessLog} onchange={() => flip('accessLog')} title={tr('List every connection', 'Записывать все соединения')}
      hint={tr('Which device opened what and where it went: proxy, direct or block. To look for a problem; it takes CPU and soon pushes out the other messages.', 'Какое устройство куда обратилось и как пошло: proxy, direct или block. Для поиска проблем: занимает процессор и быстро вытесняет остальные сообщения.')} />
  </section>

  <section class="card">
    <h3>{tr('Backup', 'Резервная копия')}</h3>
    <p class="muted small">
      {tr(
        'Servers, subscriptions and settings in one file, for w-vpn on a router and on a PC. It holds addresses and keys: do not share it. The HWID stays out of it.',
        'Серверы, подписки и настройки одним файлом, для w-vpn и на роутере, и на компьютере. Внутри адреса и ключи, никому его не отдавайте. HWID в него не входит.',
      )}
    </p>
    <div class="row">
      <a class="button" href="/api/backup" download>{tr('Save to a file…', 'Сохранить в файл…')}</a>
      <button onclick={() => restoreInput.click()}>{tr('Restore…', 'Восстановить…')}</button>
      <input type="file" accept=".json,application/json" hidden bind:this={restoreInput} onchange={restore} />
    </div>
  </section>

  <section class="card">
    <div class="section-head">
      <h3>{tr('Sign-in', 'Вход')}</h3>
      <!-- the sidebar's Sign out is hidden on a phone: this one is there everywhere -->
      <button onclick={signOut}>{tr('Sign out', 'Выйти')}</button>
    </div>
    <div class="grid2">
      <label class="field">{tr('New name (empty: the same)', 'Новое имя (пусто: прежнее)')} <input bind:value={pw.username} autocomplete="username" /></label>
      <label class="field">{tr('Current password', 'Текущий пароль')} <input type="password" bind:value={pw.current} autocomplete="current-password" /></label>
      <label class="field">{tr('New password', 'Новый пароль')} <input type="password" bind:value={pw.password} autocomplete="new-password" /></label>
      <label class="field">{tr('New password again', 'Новый пароль ещё раз')} <input type="password" bind:value={pw.confirm} autocomplete="new-password" /></label>
    </div>
    <button disabled={!pw.current || !pw.password} onclick={changePassword}>{tr('Change the password', 'Сменить пароль')}</button>
  </section>

  {#if system}
    <section class="card">
      <div class="section-head flat">
        <div>
          w-vpn {system.version} · Xray {system.xrayVersion}
          <div class="muted small">{system.lanIface} {system.containerIp}</div>
        </div>
        <button onclick={showEffective}>{tr('Show the running config', 'Показать рабочий конфиг')}</button>
      </div>
    </section>
  {/if}
{/if}

{#if effective}
  <Modal title={tr('The config Xray runs with', 'Конфиг, с которым работает Xray')} wide onClose={() => (effective = null)}>
    <JsonEditor value={effective} rows={26} readonly />
  </Modal>
{/if}
