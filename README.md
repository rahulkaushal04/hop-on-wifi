<div align="center">

<img src="web/static/logo.svg" alt="" width="96" height="96">

# Hop-on

**Let guests onto your internet without telling them your Wi-Fi password.**

Hop-on adds a second Wi-Fi name to your router, just for guests. They scan a QR code to join, and you switch it off when they leave.

![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)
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

To support another router, you [write one Go file](CONTRIBUTING.md#add-a-router).

## Quick start

You need a computer on your home network.

To use a ready-made program, download the file for your computer from the [latest release](https://github.com/rahulkaushal04/hop-on-wifi/releases/latest), unpack it, and run `./hopon` (`hopon.exe` on Windows) from that folder.

| Computer | File |
|---|---|
| Mac with Apple silicon | `hopon-darwin-arm64.tar.gz` |
| Intel Mac | `hopon-darwin-amd64.tar.gz` |
| Linux PC | `hopon-linux-amd64.tar.gz` |
| Raspberry Pi, 64-bit OS | `hopon-linux-arm64.tar.gz` |
| Raspberry Pi, 32-bit OS | `hopon-linux-armv6.tar.gz` |
| Windows | `hopon-windows-amd64.zip` |

The programs are not signed, so macOS or Windows may block the first run. On a Mac, open **System Settings > Privacy & Security** and choose **Open Anyway**.

You can also run it from source with [Go](https://go.dev/dl/) 1.27 or newer:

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
2. Sign in with your router's admin login, often printed on its sticker.
3. Choose **New pass**, give it a name and a time limit, and share the QR code.

**To use your phone:** open **Settings**, set a 6-digit PIN, then open the address shown there.

Read [Before you use it](#before-you-use-it) first: a pass takes over one of your router's spare networks.

## Before you use it

- A pass **overwrites one of the router's three extra 2.4 GHz networks**. Networks already switched on are left alone.
- **Check that a pass cannot reach your own network.** While joined to a pass, open `http://192.168.1.1`. If the router page loads, they can, and they can also reach Hop-on's PIN screen.
- **Keep Hop-on running and signed in.** That is how it removes a timed pass. A computer that is off or asleep cannot.
- What others do on your connection can be traced to you, so share only with people you trust.
- Never charge for access, and check your internet provider's terms.

## How it works

<picture><source media="(prefers-color-scheme: dark)" srcset="assets/how-it-works-dark.svg"><img src="assets/how-it-works-light.svg" alt="How it works: you use Hop-on from your computer, or from your phone with a PIN. Hop-on runs on your computer and signs in to your router, which switches a spare network on or off. The router confirms before Hop-on shows the pass. Their phone scans the QR code to join." width="880"></picture>

Hop-on signs in to your router's admin pages and switches a spare network on or off, as you would by hand. It shows a pass as on or off only after the router confirms it.

## Options

<details>
<summary>Flags and building for other machines</summary>

| Flag | Default | What it sets |
|---|---|---|
| `-router` | `https://192.168.1.1` | Your router's address |
| `-port` | `8765` | Port for the Hop-on screen |
| `-data` | `hop-on` in your user config folder | Where the PIN, pass names and router certificate are kept |

You can also build for another machine yourself. That machine does not need Go. For a 64-bit Raspberry Pi:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o hopon .
```

For a 32-bit Raspberry Pi OS, use `GOARCH=arm GOARM=7`, or `GOARM=6` on a Pi Zero or Pi 1.

Copy it to the Pi. In these commands, replace `pi@raspberrypi.local` with your Pi's username and address:

```bash
scp hopon pi@raspberrypi.local:
```

Router sign-in and PIN setup only work on the machine running Hop-on. If your Pi has no screen, start Hop-on through an SSH tunnel:

```bash
ssh -t -L 8765:127.0.0.1:8765 pi@raspberrypi.local ./hopon
```

Then open http://127.0.0.1:8765 on your computer. Hop-on may stop when the SSH session closes. Timed passes are only removed while it runs, so use `tmux` or a service to keep it running. After a restart, start it and sign in again.

Hop-on is developed on macOS. It has not been run on other systems.

</details>

## Security and privacy

- Hop-on runs only on your home network. It has no cloud service or accounts, does no tracking and never looks at what anyone browses.
- The router password is typed only on the computer running Hop-on, kept in memory and never saved. After a restart, sign in again.
- The router's certificate is self-signed. Hop-on remembers the one it sees at your first successful sign-in and sends nothing to a different one, so make that first sign-in on your own network.
- Phone access is **plain HTTP**. Someone on your home Wi-Fi could capture the PIN.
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

Connected devices, blocking a device, main Wi-Fi settings, 5 GHz passes, family roles, start on boot, and other routers (Jio and more).

## Contributing

Help is welcome, especially support for more routers. [CONTRIBUTING.md](CONTRIBUTING.md) covers the layout, tests and rules.

## Licence

[MIT](LICENSE)
