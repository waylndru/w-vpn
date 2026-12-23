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

## Not tested yet

Put off for now; to check before a public release.

- Sleep and waking up with the VPN on, with and without the kill switch.
- A change of network: Wi-Fi to cable, another Wi-Fi, no network for a while.
- IPv6: the TUN carries only IPv4. Whether IPv6 traffic goes past the VPN without the kill switch, and whether the
  kill switch stops it.
