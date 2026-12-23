// Ready-made rules for servers added by a link; the Windows app has the same.
const localIp = { type: 'field', ip: ['geoip:private'], outboundTag: 'direct' };
const localSites = { type: 'field', domain: ['geosite:private'], outboundTag: 'direct' };

export const presets = {
  all: { domainStrategy: 'IPIfNonMatch', rules: [localIp, localSites] },
  russia: {
    domainStrategy: 'IPIfNonMatch',
    rules: [
      localIp,
      localSites,
      { type: 'field', protocol: ['bittorrent'], outboundTag: 'direct' },
      { type: 'field', domain: ['geosite:category-ru', 'geosite:ru-available-only-inside', 'regexp:.*\\.ru$', 'regexp:.*\\.xn--p1ai$'], outboundTag: 'direct' },
      { type: 'field', ip: ['geoip:ru'], outboundTag: 'direct' },
    ],
  },
  blocked: {
    domainStrategy: 'IPIfNonMatch',
    rules: [
      localIp,
      { type: 'field', domain: ['geosite:ru-blocked'], outboundTag: 'proxy' },
      { type: 'field', ip: ['geoip:ru-blocked'], outboundTag: 'proxy' },
      { type: 'field', network: 'tcp,udp', outboundTag: 'direct' },
    ],
  },
};

// the same rules whatever the order of the keys
const canon = (v) =>
  Array.isArray(v) ? v.map(canon) : v && typeof v === 'object' ? Object.keys(v).sort().map((k) => [k, canon(v[k])]) : v;

export function presetOf(routing) {
  const want = JSON.stringify(canon(routing));
  return Object.keys(presets).find((k) => JSON.stringify(canon(presets[k])) === want) || 'own';
}
