<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';
  import JsonEditor from '../components/JsonEditor.svelte';

  // Outbound tags available to rules for share-link servers.
  const presets = {
    'Proxy everything': {
      domainStrategy: 'IPIfNonMatch',
      rules: [
        { type: 'field', ip: ['geoip:private'], outboundTag: 'direct' },
        { type: 'field', domain: ['geosite:private'], outboundTag: 'direct' },
      ],
    },
    'Bypass Russia': {
      domainStrategy: 'IPIfNonMatch',
      rules: [
        { type: 'field', ip: ['geoip:private'], outboundTag: 'direct' },
        { type: 'field', domain: ['geosite:private'], outboundTag: 'direct' },
        { type: 'field', protocol: ['bittorrent'], outboundTag: 'direct' },
        { type: 'field', domain: ['geosite:category-ru', 'geosite:ru-available-only-inside', 'regexp:.*\\.ru$', 'regexp:.*\\.xn--p1ai$'], outboundTag: 'direct' },
        { type: 'field', ip: ['geoip:ru'], outboundTag: 'direct' },
      ],
    },
    'Only blocked sites': {
      domainStrategy: 'IPIfNonMatch',
      rules: [
        { type: 'field', ip: ['geoip:private'], outboundTag: 'direct' },
        { type: 'field', domain: ['geosite:ru-blocked'], outboundTag: 'proxy' },
        { type: 'field', ip: ['geoip:ru-blocked'], outboundTag: 'proxy' },
        { type: 'field', network: 'tcp,udp', outboundTag: 'direct' },
      ],
    },
  };

  let settings = $state(null);
  let routing = $state('');
  let dns = $state('');
  let saving = $state(false);

  onMount(async () => {
    try {
      settings = await api.get('/api/settings');
      routing = JSON.stringify(settings.linkRouting, null, 2);
      dns = JSON.stringify(settings.linkDns, null, 2);
    } catch (e) {
      fail(e);
    }
  });

  function usePreset(name) {
    routing = JSON.stringify(presets[name], null, 2);
  }

  async function save() {
    saving = true;
    try {
      await api.put('/api/settings', { ...settings, linkRouting: JSON.parse(routing), linkDns: JSON.parse(dns) });
      ok('Routing saved');
    } catch (e) {
      fail(e);
    } finally {
      saving = false;
    }
  }
</script>

<div class="page-head">
  <h2>Routing</h2>
  <button class="primary" disabled={saving || !settings} onclick={save}>{saving ? 'Saving…' : 'Save'}</button>
</div>

<div class="banner info">
  These rules apply to servers added from <b>share links</b>. Servers from <b>Xray JSON</b> (Remnawave templates) use the routing,
  DNS and balancers of their own config. To keep traffic out of the tunnel at the router instead, use address lists in the router's mangle rules.
</div>

{#if settings}
  <section class="card">
    <div class="section-head">
      <h3>Rules</h3>
      <div class="presets">
        {#each Object.keys(presets) as p}
          <button class="ghost small" onclick={() => usePreset(p)}>{p}</button>
        {/each}
      </div>
    </div>
    <p class="muted small">
      Xray <code>routing</code> object. Outbound tags: <code>proxy</code> (the server), <code>direct</code>, <code>block</code>.
      Traffic no rule matches goes to <code>proxy</code>. Geo categories come from the geo files in Settings.
    </p>
    <JsonEditor bind:value={routing} rows={20} />
  </section>

  <section class="card">
    <h3>DNS</h3>
    <p class="muted small">
      Xray <code>dns</code> object, used to resolve domains for routing and, if enabled in Settings, to answer the LAN's DNS queries.
    </p>
    <JsonEditor bind:value={dns} rows={10} />
  </section>
{/if}
