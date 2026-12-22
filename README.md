<div align="center">

<img src="web/static/logo.svg" alt="" width="96" height="96">

# Hop-on

**Temporary Wi-Fi you can share by QR code, on your own router.**

Create a temporary Wi-Fi, share its code, and revoke it when you like. Your own Wi-Fi password stays private.

Make one for a board game session, a study group or guests staying over.

![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)
[![Licence: MIT](https://img.shields.io/badge/licence-MIT-2a41cc)](LICENSE)
![Router: Airtel AOT5221ZY](https://img.shields.io/badge/router-Airtel%20AOT5221ZY-555)

[Quick start](#quick-start) · [How it works](#how-it-works) · [Security](#security-and-privacy) · [Troubleshooting](#troubleshooting) · [Contributing](CONTRIBUTING.md)

<picture><source media="(prefers-color-scheme: dark)" srcset="assets/demo-dark.webp"><img src="assets/demo-light.webp" alt="Demo: sign in to the router, create passes named Board game session and Study group, show their QR codes, then revoke one with two clicks" width="800"></picture>

</div>

## What you get

- **A separate network for each pass**, with its own key and QR code. Up to 3 at once.\n- **Others see only `Hop-on 1`, `2` or `3`.** The name you type for a pass stays inside Hop-on.
- **Time limits:** 30 minutes, 1, 3, 6 or 24 hours, or until you revoke.
- **Revoke in two taps**, so nobody is cut off by accident. The network is switched off and its key replaced.
- **Works from your phone** on home Wi-Fi, protected by a 6-digit PIN.
- **Live updates:** a change on one screen shows on the others.
- **Private by design:** no cloud, no account, no tracking. One program on your own computer.

## Supported router

**Airtel AOT5221ZY**. Hop-on is not affiliated with or endorsed by Airtel.

Have another router? [Adding one](CONTRIBUTING.md#add-a-router) means writing one Go file.

## Quick start

You need [Go](https://go.dev/dl/) 1.27 or newer, and a computer on your home network. The built program needs nothing else.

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
- What others do on your connection can be traced to you, so share only with people you trust.\n- Never charge for access, and check your internet provider's terms.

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

Build a binary for another machine, for example a Raspberry Pi:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o hopon .
```

Hop-on is developed on macOS. It has not been run on other systems.

</details>

## Security and privacy

- Runs only inside your home: no cloud, accounts or tracking. It never looks at what anyone browses.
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
