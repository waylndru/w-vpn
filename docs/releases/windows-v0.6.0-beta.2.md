Second test build of w-vpn for Windows 11, 64-bit. Everything for this PC is now in the window.

- Routing and DNS page for servers added by a link: all through the VPN, Russia direct, only blocked sites, or your own rules. Servers that come as Xray JSON keep the rules of their provider.
- Geo files named in a provider's Xray JSON (`geodata`) are downloaded by themselves, kept without duplicates and updated without cutting the VPN. The common ones are updated with a button.
- Xray version: shown and changed in the settings. A version that does not accept the current config is not installed.
- Backup to a file and restore. The HWID is no longer in the file and is never overwritten by one.
- View, copy and edit a server's config. An update of its subscription brings the provider's version back.
- A button in the server list updates the subscription.
- A clear message when a rule needs a geo list that the file does not have.

**Install or update:** unpack the whole archive, start `w-vpn.exe`, press Install or Update.
**Remove:** `& "C:\Program Files\w-vpn\w-vpn-service.exe" uninstall` in PowerShell as administrator.

Known limits:

- Xray v26.12.22 refuses VLESS configs in the old format (`settings.vnext`), which many panels still send. With those, stay on v26.11.9, which is included.
- The files are not signed, so Windows may warn about an unknown publisher.
- Not tested yet: sleep, changing networks, IPv6 (it may go past the VPN).

The router images are not affected; their latest version is v0.5.0.
