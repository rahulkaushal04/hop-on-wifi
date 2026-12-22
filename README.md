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
![Router: Airtel AOT5221ZY](https://img.shields.io/badge/router-Airtel%20AOT5221ZY-555)

[Quick start](#quick-start) · [How it works](#how-it-works) · [Security](#security-and-privacy) · [Troubleshooting](#troubleshooting) · [Contributing](CONTRIBUTING.md)

<picture><source media="(prefers-color-scheme: dark)" srcset="assets/demo-dark.webp"><img src="assets/demo-light.webp" alt="Demo: sign in to the router, create passes named Board game session and Study group, one with a custom time limit, show their QR codes, then revoke one with two clicks" width="800"></picture>

</div>

## Why use it

Say you host board game nights, and different people from your community come each time. Without Hop-on, you give your Wi-Fi password to every new person, and they keep it after they leave.

With Hop-on:

1. **Before they arrive,** open Hop-on and choose **New pass**. A pass is a guest Wi-Fi with its own password, which you never have to type or read out.
2. **When they arrive,** show the QR code. They point their phone camera at it and join. They don't need an app.
3. **When they leave,** choose **Revoke** to switch the pass off, or let its time limit do it.

Hop-on is not a phone app or a new router. It is a small program that runs on a computer at home and changes your router's settings for you.

## Good to know

- You can have up to 3 passes at once, for example one per group.
- Guests see a network called `Hop-on 1`, `2` or `3`, not the name you gave the pass.
- A pass lasts from 5 minutes to 7 days, or until you switch it off. Keep the computer running so Hop-on can switch it off on time.
- You can manage passes from your phone on your home Wi-Fi, using a 6-digit PIN.
- There is no cloud service, account or tracking.
- It works with one router so far, the Airtel AOT5221ZY.

## Supported router

**Airtel AOT5221ZY**. Hop-on is not affiliated with or endorsed by Airtel.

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
3. Choose **New pass**, give it a name and a time limit, and share the QR code.

**To use your phone:** open **Settings**, set a 6-digit PIN, then open the address shown there.

Read [Before you use it](#before-you-use-it) first.

## Before you use it

- Your router can run three extra Wi-Fi networks besides your main one. Each pass uses one of them and **replaces its name and password**. Hop-on leaves alone any that are already switched on. Passes use the 2.4 GHz band, not 5 GHz.
- **Check whether guests can reach your own devices.** Join a pass yourself, then open `http://192.168.1.1`. If your router's page loads, guests can reach your home network, including Hop-on's PIN screen.
- **Keep the computer on, with Hop-on running and signed in.** That is how a timed pass gets switched off. If the computer is off or asleep, Hop-on cannot do it.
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
| "This router is not supported yet" | Only the model above works for now |
| "The router's security certificate has changed" | If you reset or updated the router, delete `router-certificate.json` from the data folder |
| "All spare networks are in use" | Revoke a pass, or switch off a spare network you turned on yourself |
| Your phone stopped connecting | The computer's address may have changed. Open the new one, shown in **Settings** |

</details>

## Ideas, not built yet

Seeing and blocking connected devices, changing your main Wi-Fi settings, 5 GHz passes, different access for family members, starting with the computer, and other routers such as Jio's.

## Contributing

Help is welcome, especially support for more routers. [CONTRIBUTING.md](CONTRIBUTING.md) explains how the code is organised, how to test it and the rules for changes.

## Licence

[MIT](LICENSE)
