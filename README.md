<div align="center">

<img src="web/static/logo.svg" alt="" width="96" height="96">

# Hop-on

**Let guests onto your internet without telling them your Wi-Fi password.**

Hop-on adds a second Wi-Fi name to your router, just for guests. They scan a QR code to join, and you switch it off when they leave.

[![CI](https://github.com/rahulkaushal04/hop-on-wifi/actions/workflows/ci.yml/badge.svg)](https://github.com/rahulkaushal04/hop-on-wifi/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/rahulkaushal04/hop-on-wifi)](https://github.com/rahulkaushal04/hop-on-wifi/releases/latest)
![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)
![Platforms: macOS, Linux, Windows, Raspberry Pi](https://img.shields.io/badge/platforms-macOS%20%7C%20Linux%20%7C%20Windows%20%7C%20Raspberry%20Pi-555)
[![Licence: MIT](https://img.shields.io/badge/licence-MIT-2a41cc)](LICENSE)
![Router: Jio JCOW414](https://img.shields.io/badge/router-Jio%20JCOW414-555)
![Router: Airtel AOT5221ZY](https://img.shields.io/badge/router-Airtel%20AOT5221ZY-555)

[What you can do](#what-you-can-do) · [Quick start](#quick-start) · [How it works](#how-it-works) · [Security](#security-and-privacy) · [Troubleshooting](#troubleshooting) · [Contributing](CONTRIBUTING.md)

<picture><source media="(prefers-color-scheme: dark)" srcset="assets/demo-dark.webp"><img src="assets/demo-light.webp" alt="Demo: sign in to the router, create a pass for a board game session, then a 5 GHz pass for a study group with a custom time limit, show a password, add an hour, and revoke a pass with two clicks" width="800"></picture>

</div>

## Why use it

Say you host board game nights, and different people from your community come each time. Without Hop-on, you give your Wi-Fi password to every new person, and they keep it after they leave.

With Hop-on:

1. **Before they arrive,** open Hop-on and choose **New pass**. A pass is a guest Wi-Fi with its own password, which you never have to type or read out.
2. **When they arrive,** show the QR code. They point their phone camera at it and join. They don't need an app.
3. **When they leave,** choose **Revoke** to switch the pass off, or let its time limit do it.

Hop-on is not a phone app or a new router. It is a small program that runs on a computer at home and changes your router's settings for you.

## What you can do

<div align="center">

<picture><source media="(prefers-color-scheme: dark)" srcset="assets/phone-dark.webp"><img src="assets/phone-light.webp" alt="Three phone screens: the list of passes, a pass with its QR code and time left, and the New pass form with time limits and a choice of 2.4 or 5 GHz" width="800"></picture>

</div>

- **Make a pass** for 30 minutes, 1, 3, 6 or 24 hours, your own length from 5 minutes to 7 days, or until you revoke it.
- **Choose the band.** Both routers offer 2.4 GHz and 5 GHz passes.
- **Share it** as a QR code, or show or copy the password for a device that cannot scan.
- **Add 1 hour** to a pass that is running out, or **revoke** it at once.
- **Run it from your phone** on your home Wi-Fi, with a 6-digit PIN. On an iPhone or iPad, **Share > Add to Home Screen** gives it an icon.
- **Trust what you see.** A pass shows as on or off only after the router confirms it, and Hop-on reads the router again every 5 minutes.

There is no cloud service, account or tracking.

Guests see a network named like `Hop-on 1 K7Q`, with `5G` added on 5 GHz, not the name you gave the pass. Every pass gets a new ending, so a phone or laptop that joined an earlier one does not try its old password.

## Supported routers

**Airtel AOT5221ZY**. Up to six passes, three on each band. Hop-on is not affiliated with or endorsed by Airtel.

**Jio Centrum JCOW414 (experimental, firmware R2.61)**. Up to four passes, two on 2.4 GHz (AP2 and AP3) and two on 5 GHz (AP5 and AP6). Keep the original profile assignments. AP1 and AP4 are reserved for your main networks. If your gateway is at `192.168.29.1`, start Hop-on with `./hopon -router https://192.168.29.1`.

Applying changes can interrupt Wi-Fi on the same band. For a more reliable connection, run Hop-on over Ethernet or on the other band. Jio hides saved passwords. After signing out or restarting Hop-on, you can still revoke an existing pass. To share a QR code again, revoke the pass and create a new one.

Have a different router? Hop-on will not work with it yet. If you write code, you can [add support for it](CONTRIBUTING.md#add-a-router).

## Quick start

You need a computer on your home network.

Download the file for your computer from the [latest release](https://github.com/rahulkaushal04/hop-on-wifi/releases/latest) and unpack it, usually by double-clicking the file. On Windows, double-click `hopon.exe`. On a Mac or Linux, open a terminal in the unpacked folder and run `./hopon`. Leave that window open while you use Hop-on.

| Computer | File |
|---|---|
| Mac with Apple silicon | `hopon-darwin-arm64.tar.gz` |
| Intel Mac | `hopon-darwin-amd64.tar.gz` |
| Linux PC | `hopon-linux-amd64.tar.gz` |
| Raspberry Pi, 64-bit OS | `hopon-linux-arm64.tar.gz` |
| Raspberry Pi, 32-bit OS | `hopon-linux-armv6.tar.gz` |
| Windows | `hopon-windows-amd64.zip` |

Your computer may warn you or block Hop-on the first time, because the download is not signed by a registered developer. On a Mac, try to run it once, then open **System Settings > Privacy & Security** and choose **Open Anyway**.

**For developers:** you can run it from the code instead, with [Go](https://go.dev/dl/) 1.27 or newer:

```bash
git clone https://github.com/rahulkaushal04/hop-on-wifi.git
```

```bash
cd hop-on-wifi
```

```bash
go run .
```

Then:

1. Open http://127.0.0.1:8765 on that computer.
2. Sign in with your router's admin username and password. They are often on a sticker on the router, and are not the same as your Wi-Fi password.
3. Choose **New pass**, give it a name and a time limit, choose a band if offered, and share the QR code.

**To use your phone:** open **Settings**, set a 6-digit PIN, then open the address shown there.

Read [Before you use it](#before-you-use-it) first.

## Before you use it

- **A pass replaces the name and password** of one of your router's spare networks. Hop-on leaves alone any that are already switched on, and counts them as taken.
- **Keep the computer on, with Hop-on running and signed in.** That is how a timed pass gets switched off. Airtel also provides a backup timer on 2.4 GHz. Jio relies on Hop-on for expiry.
- **Making or revoking a pass can restart the router's Wi-Fi**, so devices on it may drop for a few seconds.
- **If you use mesh Wi-Fi (EasyMesh)**, it may use one of the 5 GHz spares. Leave that one switched on and Hop-on will not touch it.
- **Check whether guests can reach your own devices.** Join a pass yourself, then open `http://192.168.1.1`. If your router's page loads, guests can reach your home network, including Hop-on's PIN screen.
- What others do on your connection can be traced to you, so share only with people you trust.
- Never charge for access, and check your internet provider's terms.

## How it works

<picture><source media="(prefers-color-scheme: dark)" srcset="assets/how-it-works-dark.svg"><img src="assets/how-it-works-light.svg" alt="How it works: you use Hop-on from your computer, or from your phone with a PIN. Hop-on runs on your computer and signs in to your router, which switches a spare network on or off. The router confirms before Hop-on shows the pass. Their phone scans the QR code to join." width="880"></picture>

Your router has a settings page where you can switch extra Wi-Fi networks on and off. Hop-on signs in to that page and does it for you. It says a pass is on or off only after the router confirms it.

## Options

<details>
<summary>Advanced: settings and Raspberry Pi</summary>

Add these after the program name, for example `./hopon -port 9000`.

| Option | Default | What it sets |
|---|---|---|
| `-router` | `https://192.168.1.1` | Your router's address |
| `-port` | `8765` | Port for the Hop-on screen |
| `-data` | a `hop-on` folder in your user settings folder | Where the PIN, pass names and router certificate are saved |

The release has ready-made Raspberry Pi files. To build one from the code yourself, on a computer with Go, for a 64-bit Pi:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o hopon .
```

For a 32-bit Raspberry Pi OS, use `GOARCH=arm GOARM=7`, or `GOARM=6` on a Pi Zero or Pi 1.

Copy it to the Pi. In these commands, replace `pi@raspberrypi.local` with your Pi's username and address:

```bash
scp hopon pi@raspberrypi.local:
```

Router sign-in and PIN setup only work on the machine running Hop-on. If your Pi has no screen, start Hop-on from your computer with this command, which lets your browser reach it:

```bash
ssh -t -L 8765:127.0.0.1:8765 pi@raspberrypi.local ./hopon
```

Then open http://127.0.0.1:8765 on your computer. Hop-on may stop when you close that terminal. Timed passes are only removed while it runs, so use `tmux` or a service to keep it running. After a restart, start it and sign in again.

Hop-on is developed on macOS. It has not been run on other systems.

### Start it with the computer

Hop-on can start by itself, but you still sign in to the router after every restart, because the password is never saved. Replace `/full/path/to/hopon` below.

On a Mac, save this as `~/Library/LaunchAgents/hopon.plist`, then log out and in:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
  <key>Label</key><string>hopon</string>
  <key>ProgramArguments</key><array><string>/full/path/to/hopon</string></array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
</dict></plist>
```

On Linux or a Raspberry Pi, save this as `~/.config/systemd/user/hopon.service`:

```ini
[Service]
ExecStart=/full/path/to/hopon
Restart=on-failure

[Install]
WantedBy=default.target
```

```bash
systemctl --user enable --now hopon
```

On a Pi that nobody logs in to, also run `loginctl enable-linger`.

</details>

## Security and privacy

- Hop-on runs only on your home network. It has no cloud service or accounts, does no tracking and never looks at what anyone does online.
- You type the router password only on the computer running Hop-on. It is never saved to disk, so sign in again after a restart.
- Do your first sign-in on your own home network. Hop-on remembers your router's security certificate then, and later sends nothing to a device with a different one.
- Phone access is **not encrypted** (plain HTTP). Someone on your home Wi-Fi could capture the PIN.
- Five wrong PINs lock phone sign-in for 15 minutes. Setting a new PIN on the computer lifts the lock.
- Anyone using your computer can press the buttons while Hop-on is running.

## Troubleshooting

<details>
<summary>Common messages and what to do</summary>

| You see | What to do |
|---|---|
| "Could not talk to the router" | Check that the computer is on your home network. If the router is not at `192.168.1.1`, use `-router` |
| "Router sign-in failed, or another admin session is open" | Check the login, and sign out of the router's own admin page. **The router locks after 3 wrong tries** |
| "This router is not supported yet" | Check the supported models above |
| "The router's security certificate has changed" | If you reset or updated the router, delete `router-certificate.json` from the data folder |
| "All spare 2.4 GHz networks are in use" (or 5 GHz) | Revoke a pass, choose the other band if available, or switch off a spare network you turned on yourself |
| "The router did not confirm the new pass" | The computer may have lost Wi-Fi while the router restarted it. Reconnect, then choose **Check again** (the round arrow) |
| A guest device says the password is wrong | Forget the network on that device, then scan the code again |
| Your phone stopped connecting | The computer's address may have changed. Open the new one, shown in **Settings** |

</details>

## Ideas, not built yet

Seeing and blocking connected devices, changing your main Wi-Fi settings, different access for family members, and more router models.

## Contributing

Help is welcome, especially support for more routers. [CONTRIBUTING.md](CONTRIBUTING.md) explains how the code is organised, how to test it and the rules for changes.

## Licence

[MIT](LICENSE)
