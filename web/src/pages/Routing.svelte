<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import { tr } from '../lib/i18n.svelte.js';
  import { putSettings } from '../lib/settings.js';
  import { presets, presetOf } from '../lib/presets.js';
  import JsonEditor from '../components/JsonEditor.svelte';
  import Seg from '../components/Seg.svelte';

  let loaded = $state(false);
  let choice = $state('all');
  let rules = $state('');
  let dns = $state('');
  let saved = $state({ choice: 'all', rules: '', dns: '' });
  let saving = $state(false);

  const pretty = (v) => JSON.stringify(v ?? {}, null, 2);
  const dirty = $derived(loaded && (rules !== saved.rules || dns !== saved.dns));

  onMount(async () => {
    try {
      const s = await api.get('/api/settings');
      saved = { choice: presetOf(s.linkRouting), rules: pretty(s.linkRouting), dns: pretty(s.linkDns) };
      ({ choice, rules, dns } = saved);
      loaded = true;
    } catch (e) {
      fail(e);
    }
  });

  // a ready-made set works at once; own rules are written first
  async function pick(id) {
    choice = id;
    if (id === 'own') return;
    rules = pretty(presets[id]);
    if (!(await store({ linkRouting: presets[id] }))) ({ rules, choice } = saved);
  }

  function parse(text, what) {
    try {
      return JSON.parse(text);
    } catch (e) {
      throw new Error(`${what}: ${e.message}`);
    }
  }

  async function save() {
    try {
      await store({ linkRouting: parse(rules, tr('Rules', 'Правила')), linkDns: parse(dns, 'DNS') });
    } catch (e) {
      fail(e);
    }
  }

  async function store(changes) {
    saving = true;
    const sent = { choice, rules, dns }; // what is typed from here on is not saved yet
    try {
      await putSettings(changes);
      saved = { ...sent, dns: 'linkDns' in changes ? sent.dns : saved.dns };
      ok(tr('Saved', 'Сохранено'));
      return true;
    } catch (e) {
      fail(e);
      return false;
    } finally {
      saving = false;
    }
  }

  const options = $derived([
    ['all', tr('All through the VPN', 'Всё через VPN')],
    ['russia', tr('Russia direct', 'Россия напрямую')],
    ['blocked', tr('Only blocked sites', 'Только заблокированное')],
    ['own', tr('Own rules', 'Свои правила')],
  ]);
  const hints = $derived({
    all: tr('Only the local network stays direct.', 'Напрямую остаётся только локальная сеть.'),
    russia: tr('Russian sites and addresses and torrents go past the VPN.', 'Российские сайты и адреса, а также торренты идут мимо VPN.'),
    blocked: tr('Sites blocked in Russia go through the VPN, the rest direct.', 'Через VPN идут сайты, заблокированные в России, остальное напрямую.'),
    own: tr(
      'The Xray "routing" object. Tags: proxy is the server, direct is past the VPN, block. What no rule names goes to proxy.',
      'Объект routing из Xray. Теги: proxy это сервер, direct мимо VPN, block запрет. Всё, чего нет в правилах, идёт в proxy.',
    ),
  });
</script>

<div class="page-head">
  <h2>{tr('Routing', 'Маршруты')}</h2>
  {#if dirty}
    <div class="row">
      <button onclick={() => ({ choice, rules, dns } = saved)}>{tr('Cancel', 'Отмена')}</button>
      <button class="primary" disabled={saving} onclick={save}>{tr('Save', 'Сохранить')}</button>
    </div>
  {/if}
</div>

<p class="muted plain">
  {tr(
    'For servers added by a link. Servers that come as Xray JSON follow the rules of their provider. What reaches the tunnel at all is decided by the router: its address lists and mangle rules.',
    'Для серверов, добавленных ссылкой. Серверы в формате Xray JSON работают по правилам провайдера. Что вообще попадёт в туннель, решает сам роутер: списки адресов и правила mangle.',
  )}
</p>

{#if loaded}
  <section class="card">
    <h3>{tr('Where traffic goes', 'Куда идёт трафик')}</h3>
    <Seg {options} value={choice} onpick={pick} disabled={saving} label={tr('Where traffic goes', 'Куда идёт трафик')} />
    <p class="muted small mt">{hints[choice]}</p>
    {#if choice === 'own'}<div class="mt"><JsonEditor bind:value={rules} rows={18} label={tr('Own rules', 'Свои правила')} /></div>{/if}
  </section>

  <section class="card">
    <h3>DNS</h3>
    <p class="muted small">
      {tr(
        'The Xray "dns" object: how names are found for the rules and, if the DNS server is on in Settings, for the local network.',
        'Объект dns из Xray: как определяются адреса для правил и, если в настройках включён DNS-сервер, для локальной сети.',
      )}
    </p>
    <JsonEditor bind:value={dns} rows={9} label="DNS" />
  </section>
{/if}
