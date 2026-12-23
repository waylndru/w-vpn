First test build of w-vpn as a native Windows app. It is a VPN client of its own and needs no router. For Windows 11, 64-bit.

- Whole PC through the VPN (TUN), only the programs that follow the Windows proxy setting, or both. The local network stays direct.
- Servers from subscriptions and links, delay tests, speed, log, dark and light themes, English and Russian.
- Works as a Windows service: the VPN comes back after a restart, before you sign in. The window can be closed to the tray.
- Kill switch, off by default: while the VPN is on but down, programs get no internet instead of the direct one.

**Install:** unpack the whole archive, start `w-vpn.exe`, press Install. The same with a newer archive updates it.
**Remove:** `& "C:\Program Files\w-vpn\w-vpn-service.exe" uninstall` in PowerShell as administrator.

Known limits:

- The files are not signed, so Windows may warn about an unknown publisher.
- Not tested yet: sleep, changing networks, IPv6 (it may go past the VPN).
- Routing, DNS, Xray versions and backups are still in the web interface, opened from the settings.

The router images are not affected; their latest version is v0.5.0.
