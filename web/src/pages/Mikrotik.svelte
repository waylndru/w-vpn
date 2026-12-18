<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { ok, fail } from '../lib/toast.svelte.js';

  let system = $state(null);
  let f = $state({
    containerIp: '172.18.20.2',
    routerIp: '172.18.20.1',
    disk: 'usb1',
    image: 'waylnd/w-vpn-mikrotik:latest',
    mode: 'all',
    lanList: 'LAN',
    dns: false,
    fasttrack: true,
  });

  onMount(async () => {
    try {
      system = await api.get('/api/system');
      if (system.containerIp) f.containerIp = system.containerIp;
      if (system.gateway) f.routerIp = system.gateway;
    } catch {}
  });

  const net = $derived(f.containerIp.split('.').slice(0, 3).join('.') + '.0/30');

  const install = $derived(`# 1. Allow containers (once). Confirm within 5 minutes by pressing the
#    reset button briefly or by power-cycling the router.
/system/device-mode/update container=yes

# 2. A virtual interface for the container, in the LAN interface list
/interface/veth/add name=veth-wvpn address=${f.containerIp}/30 gateway=${f.routerIp}
/ip/address/add address=${f.routerIp}/30 interface=veth-wvpn
/interface/list/member/add list=${f.lanList} interface=veth-wvpn

# 3. Storage on the USB disk and the image registry
/container/config/set registry-url=https://registry-1.docker.io tmpdir=${f.disk}/tmp
/container/mounts/add name=wvpn-data src=/${f.disk}/w-vpn/data dst=/data

# 4. The container
/container/add remote-image=${f.image} interface=veth-wvpn \\
    root-dir=${f.disk}/w-vpn/root mounts=wvpn-data \\
    start-on-boot=yes logging=yes comment=w-vpn
# wait until /container/print shows status=stopped (the image is extracted), then:
/container/start [find where comment=w-vpn]

# Web UI: http://${f.containerIp}:8080  (admin / admin, change it in Settings)`);

  const routing = $derived.by(() => {
    const lines = [
      '# Routing table that leads into the container',
      '/routing/table/add name=wvpn fib',
      `/ip/route/add dst-address=0.0.0.0/0 gateway=${f.containerIp} routing-table=wvpn comment=w-vpn`,
      '',
      '# Addresses that never go into the tunnel: private networks and the container itself',
      ...['10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16', '100.64.0.0/10', '169.254.0.0/16', '224.0.0.0/4'].map(
        (a) => `/ip/firewall/address-list/add list=wvpn-bypass address=${a}`,
      ),
      '',
    ];
    const base = `chain=prerouting in-interface-list=${f.lanList} src-address=!${net} dst-address-type=!local connection-state=new`;
    if (f.mode === 'all') {
      lines.push('# Mark new connections from the LAN to the internet');
      lines.push(`/ip/firewall/mangle/add ${base} dst-address-list=!wvpn-bypass action=mark-connection new-connection-mark=wvpn passthrough=yes comment=w-vpn`);
    } else if (f.mode === 'dst') {
      lines.push('# Mark connections to addresses in the list "wvpn-dst" (fill it yourself, or from DNS:');
      lines.push('#   /ip/firewall/address-list/add list=wvpn-dst address=example.com)');
      lines.push(`/ip/firewall/mangle/add ${base} dst-address-list=wvpn-dst action=mark-connection new-connection-mark=wvpn passthrough=yes comment=w-vpn`);
    } else {
      lines.push('# Mark connections from devices in the list "wvpn-clients"');
      lines.push('#   /ip/firewall/address-list/add list=wvpn-clients address=192.168.88.50');
      lines.push(`/ip/firewall/mangle/add ${base} src-address-list=wvpn-clients dst-address-list=!wvpn-bypass action=mark-connection new-connection-mark=wvpn passthrough=yes comment=w-vpn`);
    }
    lines.push(`/ip/firewall/mangle/add chain=prerouting in-interface-list=${f.lanList} connection-mark=wvpn action=mark-routing new-routing-mark=wvpn passthrough=no comment=w-vpn`);
    if (f.fasttrack) {
      lines.push('');
      lines.push('# FastTrack skips mangle, so keep marked connections out of it');
      lines.push('/ip/firewall/filter/set [find where action=fasttrack-connection] connection-mark=no-mark');
    }
    if (f.dns) {
      lines.push('');
      lines.push('# Optional: resolve through the container (enable "DNS server for the LAN" in Settings first)');
      lines.push(`/ip/dns/set servers=${f.containerIp}`);
    }
    return lines.join('\n');
  });

  const undo = `/ip/firewall/mangle/remove [find where comment=w-vpn]
/ip/route/remove [find where comment=w-vpn]
/ip/firewall/address-list/remove [find where list=wvpn-bypass]
/routing/table/remove [find where name=wvpn]`;

  function copy(text) {
    navigator.clipboard?.writeText(text).then(() => ok('Copied'), fail);
  }
</script>

<div class="page-head"><h2>MikroTik setup</h2></div>

<div class="banner info">
  Commands for RouterOS 7 (tested syntax: 7.19–7.21). Option names change between versions now and then — if one is rejected,
  check it with <code>?</code> in the terminal. Nothing here runs by itself; copy each block into the router's terminal.
</div>

<section class="card">
  <h3>Parameters</h3>
  <div class="grid2">
    <label>Container address <input bind:value={f.containerIp} /></label>
    <label>Router address on the container link <input bind:value={f.routerIp} /></label>
    <label>Disk <input bind:value={f.disk} /></label>
    <label>Image <input bind:value={f.image} /></label>
    <label>LAN interface list <input bind:value={f.lanList} /></label>
    <label>
      What goes into the tunnel
      <select bind:value={f.mode}>
        <option value="all">All internet traffic of the LAN</option>
        <option value="dst">Only destinations in address list wvpn-dst</option>
        <option value="src">Only devices in address list wvpn-clients</option>
      </select>
    </label>
  </div>
  <label class="check mt"><input type="checkbox" bind:checked={f.fasttrack} /> Exclude marked connections from FastTrack</label>
  <label class="check"><input type="checkbox" bind:checked={f.dns} /> Use the container as the router's DNS server</label>
  {#if system}
    <p class="muted small mt">This container sees itself as {system.containerIp || '?'} on {system.lanIface}, gateway {system.gateway || '?'}.</p>
  {/if}
</section>

<section class="card">
  <div class="section-head"><h3>1. Install the container</h3><button class="ghost small" onclick={() => copy(install)}>Copy</button></div>
  <pre class="code">{install}</pre>
</section>

<section class="card">
  <div class="section-head"><h3>2. Send traffic into it</h3><button class="ghost small" onclick={() => copy(routing)}>Copy</button></div>
  <pre class="code">{routing}</pre>
  <p class="muted small">
    The container's own connections to VPN servers leave from {net}, which the rules exclude, so they cannot loop back.
    If the container stops, marked traffic has no route and stops too (a kill switch); remove the rules to go direct.
    IPv6 is not routed into the tunnel; if your LAN has IPv6, devices may prefer it.
  </p>
</section>

<section class="card">
  <div class="section-head"><h3>Undo the routing</h3><button class="ghost small" onclick={() => copy(undo)}>Copy</button></div>
  <pre class="code">{undo}</pre>
</section>
