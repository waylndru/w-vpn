Third test build of w-vpn for Windows 11, 64-bit. The window now manages your routers too, and it looks and moves like the web interface.

- Routers with w-vpn: add them by address and password and manage them in the same window as this PC. Only http and only addresses of a local network; the password is kept encrypted by Windows.
- The look and the animations of the web interface, one to one: flying arrows, glass, sliding highlights, the power button, the live speed chart.
- New on the server page: CPU and memory, the servers of a balancer with the one in use, and the traffic, end date and announcement of each subscription.
- A System page for this PC: what goes through the VPN, the kill switch, start with Windows, theme and language.
- Changing the theme no longer restarts the window. It can be dragged by its title bar, and resizing it is smooth.
- No web page on the PC any more: no open port, no login. The window is all there is.
- Without a graphics card the window uses much less CPU. In the tray it uses none.

**Install or update:** unpack the whole archive, start `w-vpn.exe`, press Install or Update.
**Remove:** `& "C:\Program Files\w-vpn\w-vpn-service.exe" uninstall` in PowerShell as administrator.

Known limits:

- Routers are reached only over the local network. HTTPS for remote ones comes later.
- If "Animation effects" are off in Windows, the window stands still too. That is also the case over Remote Desktop.
- Xray v26.12.22 refuses VLESS configs in the old format (`settings.vnext`), which many panels still send. With those, stay on v26.11.9, which is included.
- The files are not signed, so Windows may warn about an unknown publisher.
- Not tested yet: sleep, changing networks, IPv6 (it may go past the VPN).

The router images are not affected; their latest version is v0.5.1.
