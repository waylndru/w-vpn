# w-vpn on Windows

What it can do: [README](../README.md).

A window and a tray icon for a Windows service that runs Xray on the PC. The VPN comes back after a restart, before
anybody signs in, and stays on when the window is closed. There is no web page and no login on a PC.

Needs Windows 11, 64-bit (x64). On first start it downloads the geo files (~110 MB).

## Install

Download `w-vpn-windows-X.Y.Z.zip` from the
[latest release](https://github.com/waylndru/w-vpn/releases/latest), unpack the whole archive, start
`w-vpn.exe` and press **Install**; Windows asks for an administrator. The program goes to `C:\Program Files\w-vpn` and
into the Start menu.

The files are not signed, so Windows may warn about an unknown publisher. To check the download, compare its hash with
the one in `w-vpn-windows-X.Y.Z.zip.sha256` next to it:

```powershell
Get-FileHash .\w-vpn-windows-X.Y.Z.zip
```

## Update

The same with a newer archive: unpack it, start its `w-vpn.exe`, press **Update**. Settings are kept.

## Remove

Quit the window, then in PowerShell as administrator:

```powershell
& "C:\Program Files\w-vpn\w-vpn-service.exe" uninstall
```

This removes the service and the shortcut. These folders stay; delete them if you do not need them any more:

- `C:\Program Files\w-vpn`: the program.
- `C:\ProgramData\w-vpn`: servers, subscriptions, keys, settings, geo files. Only administrators can open it.
- `%LocalAppData%\w-vpn`, for each Windows user: theme, language and the list of routers.

## Mode

What goes through the VPN; the choice is on the System page:

- **TUN**: the traffic of all programs. It carries IPv4 only. Right for almost everybody.
- **System proxy**: only browsers and programs that follow the Windows proxy setting; the rest go direct. The proxy
  listens on this PC only, and your own proxy setting is put back when the VPN is turned off.
- **Mixed**: both at once. It helps in rare cases: a program that ties itself to the network card goes past the TUN, but
  may still follow the proxy setting.

The local network stays direct in every mode.

## Kill switch

Off by default. While the VPN is on but down, programs get no internet instead of the direct one, over
IPv4 and IPv6; the local network still works. In the "System proxy" mode it holds back only the programs that use the
proxy: the rest go direct anyway.

## Routers

Add a router by the address, name and password of its web UI and manage it in the same window. The router
needs w-vpn 0.5.1 or newer. Only `http` and only addresses of a local network (10.x, 172.16–31.x, 192.168.x). The
password is kept encrypted by Windows for your account. The PC and the routers stay independent: nothing is copied
between them.

## Backup

A backup file (Settings) works on another PC and on a router, and a router's one on a PC: servers, subscriptions, routing
and the common settings are restored. What only one of them has, or what describes the device, is restored only on the
same kind of device: the mode, the kill switch, the ports, the MTU, the router's DNS server and LAN proxy, the device's
name. The HWID is never in a backup. The file holds addresses and keys: do not give it away.

## Who can control it

Any user signed in to Windows on this PC, administrator or not, can turn the VPN on and off,
change its settings and read the servers' configs with their keys. Do not install it on a PC you share with people you
do not trust with that.
