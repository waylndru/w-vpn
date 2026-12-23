<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { bytes, ago } from '../lib/format.js';
  import Modal from '../components/Modal.svelte';
  import JsonEditor from '../components/JsonEditor.svelte';
  import XrayCore from '../components/XrayCore.svelte';
  import { theme, setTheme } from '../lib/theme.svelte.js';

  let s = $state(null);
  let system = $state(null);
  let saving = $state(false);
  let geoBusy = $state(false);
  let pw = $state({ username: '', current: '', password: '', confirm: '' });
  let effective = $state(null);
  let restoreInput;

  const uaPresets = [
    { label: 'w-vpn (own)', value: '' },
    { label: 'Happ', value: 'Happ/3.6.0' },
    { label: 'v2rayNG', value: 'v2rayNG/1.10.20' },
    { label: 'Streisand', value: 'Streisand/1.6.40' },
  ];

  async function load() {
    try {
      [s, system] = await Promise.all([api.get('/api/settings'), api.get('/api/system')]);
    } catch (e) {
      fail(e);
    }
  }
  onMount(load);

  async function save() {
    saving = true;
    try {
      await api.put('/api/settings', {
        ...s,
        dnsPort: Number(s.dnsPort),
        proxyPort: Number(s.proxyPort),
        mtu: Number(s.mtu),
        testTimeout: Number(s.testTimeout),
      });
      ok('Settings saved');
    } catch (e) {
      fail(e);
    } finally {
      saving = false;
    }
  }

  function setUA(v) {
    s.userAgent = v || `w-vpn-mikrotik/${system?.version || 'dev'}`;
  }

  function newHWID() {
    if (!confirm('A new HWID counts as a new device in the panel. Continue?')) return;
    const b = new Uint8Array(8);
    crypto.getRandomValues(b);
    s.hwid = Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
  }

  async function updateGeo() {
    geoBusy = true;
    try {
      await api.put('/api/settings', s);
      await api.post('/api/geo/update');
      ok('Geo files updated');
      system = await api.get('/api/system');
    } catch (e) {
      fail(e);
    } finally {
      geoBusy = false;
    }
  }

  async function changePassword() {
    if (pw.password !== pw.confirm) {
      fail(new Error('The new passwords do not match'));
      return;
    }
    try {
      await api.post('/api/password', { username: pw.username, current: pw.current, password: pw.password });
      ok('Password changed');
      pw = { username: '', current: '', password: '', confirm: '' };
    } catch (e) {
      fail(e);
    }
  }

  async function showEffective() {
    try {
      const res = await fetch('/api/config', { credentials: 'same-origin' });
      const text = await res.text();
      if (!res.ok) throw new Error(JSON.parse(text).error);
      effective = JSON.stringify(JSON.parse(text), null, 2);
    } catch (e) {
      fail(e);
    }
  }

  async function restore(e) {
    const file = e.target.files[0];
    if (!file) return;
    try {
      const data = JSON.parse(await file.text());
      if (!confirm('Replace all servers, subscriptions and settings with this backup?')) return;
      await api.post('/api/restore', data);
      ok('Backup restored');
      load();
    } catch (err) {
      fail(err);
    } finally {
      e.target.value = '';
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
  <h2>Settings</h2>
  <button class="primary" disabled={saving || !s} onclick={save}>{saving ? 'Saving…' : 'Save'}</button>
</div>

<XrayCore onSwitched={async () => (system = await api.get('/api/system'))} />

{#if s}
  <section class="card">
    <h3>Subscription requests</h3>
    <p class="muted small">
      Remnawave picks the response format by User-Agent and counts devices by HWID. To get Xray JSON with the own
      User-Agent, add a Response Rule in the panel that answers <code>w-vpn-mikrotik</code> with <b>XRAY_JSON</b>.
    </p>
    <label>
      User-Agent
      <input bind:value={s.userAgent} />
    </label>
    <div class="presets">
      {#each uaPresets as p}
        <button class="ghost small" onclick={() => setUA(p.value)}>{p.label}</button>
      {/each}
    </div>
    <label class="check mt"><input type="checkbox" bind:checked={s.sendHwid} /> Send HWID headers (x-hwid, x-device-os, x-ver-os, x-device-model)</label>
    <div class="grid2">
      <label>HWID <span class="row"><input class="mono" bind:value={s.hwid} /><button class="ghost small" onclick={newHWID}>New</button></span></label>
      <label>Device model <input bind:value={s.deviceModel} /></label>
      <label>Device OS <input bind:value={s.deviceOs} /></label>
      <label>OS version <input bind:value={s.osVersion} /></label>
    </div>
  </section>

  <section class="card">
    <h3>Network</h3>
    {#if system?.desktop}
      <label>
        Mode
        <select bind:value={s.mode}>
          <option value="tun">TUN: all traffic of this PC</option>
          <option value="proxy">System proxy: browsers and apps that respect it</option>
          <option value="both">TUN and system proxy</option>
        </select>
      </label>
      <label class="inline mt">Proxy port <input type="number" class="num" bind:value={s.proxyPort} disabled={s.mode === 'tun'} /></label>
    {:else}
    <div class="grid2">
      <div>
        <label class="check"><input type="checkbox" bind:checked={s.dnsEnabled} /> DNS server for the LAN</label>
        <p class="muted small">Answers DNS on this port with Xray's DNS (the server's own <code>dns</code> section for Xray JSON). Off: the router keeps resolving as it does.</p>
        <label class="inline">Port <input type="number" class="num" bind:value={s.dnsPort} disabled={!s.dnsEnabled} /></label>
      </div>
      <div>
        <label class="check"><input type="checkbox" bind:checked={s.proxyEnabled} /> SOCKS5/HTTP proxy for the LAN</label>
        <p class="muted small">For devices or apps that should use the tunnel without routing changes on the router.</p>
        <label class="inline">Port <input type="number" class="num" bind:value={s.proxyPort} disabled={!s.proxyEnabled} /></label>
      </div>
    </div>
    {/if}
    <label class="inline mt">TUN MTU <input type="number" class="num" bind:value={s.mtu} /></label>
  </section>

  <section class="card">
    <h3>Logs and testing</h3>
    <div class="grid2">
      <label>
        Xray log level
        <select bind:value={s.logLevel}>
          {#each ['debug', 'info', 'warning', 'error', 'none'] as l}<option value={l}>{l}</option>{/each}
        </select>
      </label>
      <label class="check pt"><input type="checkbox" bind:checked={s.accessLog} /> Access log (every connection; costs CPU)</label>
      <label>Delay test URL <input bind:value={s.testUrl} /></label>
      <label>Delay test timeout, s <input type="number" class="num" bind:value={s.testTimeout} /></label>
      <label class="check pt"><input type="checkbox" bind:checked={s.autoTest} /> Test every server in the background</label>
      <label class="inline">every <input type="number" min="1" max="1440" class="num" bind:value={s.autoTestMinutes} disabled={!s.autoTest} /> min</label>
      <p class="muted small">One server at a time, each in a short-lived Xray: the VPN keeps running, the router's CPU does the work.</p>
    </div>
  </section>

  <section class="card">
    <h3>Geo files</h3>
    <p class="muted small">geoip.dat and geosite.dat for <code>geoip:</code> / <code>geosite:</code> rules. The default lists (runetfreedom) include the v2fly categories plus <code>ru-blocked</code> and similar.</p>
    <label>geoip.dat URL <input bind:value={s.geoipUrl} /></label>
    <label>geosite.dat URL <input bind:value={s.geositeUrl} /></label>
    <div class="row mt">
      <button class="ghost" disabled={geoBusy} onclick={updateGeo}>{geoBusy ? 'Downloading…' : 'Update now'}</button>
      {#if system?.geo}
        {#each Object.entries(system.geo) as [name, f]}
          <span class="muted small">{name}: {bytes(f.size)}, {ago(f.modified)}</span>
        {/each}
      {/if}
    </div>
    {#each system?.geoBrought ?? [] as f}
      <p class="muted small mt">{f.file} of {f.from.join(', ')}: {f.size ? `${bytes(f.size)}, ${ago(f.modified)}` : 'downloaded when needed'}</p>
    {/each}
  </section>
{/if}

<section class="card">
  <div class="section-head">
    <h3>Appearance</h3>
    <div class="seg" role="radiogroup" aria-label="Theme">
      {#each [['light', 'Light'], ['dark', 'Dark']] as [id, label]}
        <button role="radio" aria-checked={theme.current === id} class:on={theme.current === id} onclick={() => setTheme(id)}>{label}</button>
      {/each}
    </div>
  </div>
  <p class="muted small">Kept in this browser only.</p>
</section>

<section class="card">
  <div class="section-head">
    <h3>Account</h3>
    <!-- the sidebar's Sign out is hidden on a phone: this one is there everywhere -->
    <button class="ghost small" onclick={signOut}>Sign out</button>
  </div>
  <div class="grid2">
    <label>New username <input bind:value={pw.username} placeholder="Keep current" autocomplete="username" /></label>
    <label>Current password <input type="password" bind:value={pw.current} autocomplete="current-password" /></label>
    <label>New password <input type="password" bind:value={pw.password} autocomplete="new-password" /></label>
    <label>Repeat new password <input type="password" bind:value={pw.confirm} autocomplete="new-password" /></label>
  </div>
  <button class="ghost mt" disabled={!pw.current || !pw.password} onclick={changePassword}>Change password</button>
</section>

<section class="card">
  <h3>Backup and diagnostics</h3>
  <div class="row">
    <a class="button ghost" href="/api/backup" download>Download backup</a>
    <button class="ghost" onclick={() => restoreInput.click()}>Restore from file…</button>
    <input type="file" accept=".json,application/json" hidden bind:this={restoreInput} onchange={restore} />
    <button class="ghost" onclick={showEffective}>Show running config</button>
  </div>
  {#if system}
    <p class="muted small mt">w-vpn {system.version} · Xray {system.xrayVersion} · LAN {system.lanIface} {system.containerIp}</p>
  {/if}
</section>

{#if effective}
  <Modal title="Config Xray runs with" wide onClose={() => (effective = null)}>
    <JsonEditor value={effective} rows={28} readonly />
  </Modal>
{/if}
