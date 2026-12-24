# Windows app: ideas for later

Not part of the first versions. Each idea needs its own design before any code. What is still to be tested is at the end.

## Choosing which apps go through the VPN

Pick programs on the PC that use the VPN, or the ones that bypass it.

- Xray's routing rules have a `process` field, so this may need no driver of our own. To check on Windows: how it
  matches (name or full path), and whether it works for traffic that comes in through the TUN.
- Open question: Remnawave templates run as written, so where do the user's app rules go relative to the
  template's own rules?

## Syncing servers and subscriptions between the PC and routers

Copy or keep in step the servers and subscriptions of the app and of the routers added to it.

- Only when the user asks for it. The app and the containers are independent: nothing happens between them on
  its own.
- Open questions: a one-time copy or a lasting sync; which side wins when both changed; what happens to servers
  renamed by the user.
- The HWID must not be copied: every device has its own.

## Routing sent by a subscription (for the routers too)

Panels send routing profiles as links made for one app: `happ://routing/onadd/{base64}`, `incy://routing/...`, in the
`routing` header or in the body of the subscription. We ignore them: a profile for another app is not meant for us.

- Later we get a scheme of our own, for example `w-vpn://routing/...`. Until then routing comes only with an Xray JSON
  config, or there is none.
- The format of Happ, for comparison: https://www.happ.su/main/ru/dev-docs/routing. The base64 is JSON with the lists
  `DirectSites`, `DirectIp`, `ProxySites`, `ProxyIp`, `BlockSites`, `BlockIp`, DNS, `Geoipurl`, `Geositeurl` and
  `LastUpdated` (a newer date means: download the geo files again).
- For a JSON subscription Happ takes only the geo files from the profile, not its rules.

## Routers outside the local network (HTTPS)

The app takes only http and only addresses of RFC 1918. HTTPS comes later.

- The container has no certificate of its own. On a home router only a DNS challenge would work to get one.
- The other way is a reverse proxy with a certificate in front of it; then the app only has to accept `https://`.
- Before that the sign-in needs a limit on tries: now a wrong password only costs a pause of 0.7 seconds.

## Tested before 0.6.0, and what is left

Tested on a virtual machine with two network adapters:

- A change of network and no network at all, with and without the kill switch: the VPN comes back within seconds, nothing goes direct.
- IPv6 past the VPN, watched on the gateway: nothing with the TUN, with or without the kill switch, also while Xray keeps
  dying. In the "Browsers" mode IPv6 goes direct, as other programs do.
- Signing out of Windows with the VPN on: Xray keeps running.

Not tested:

- Sleep and waking up with the VPN on: the virtual machine cannot sleep.
- IPv6 of a real provider.
