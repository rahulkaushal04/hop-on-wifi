# Contributing to Hop-on

Thank you for helping. Hop-on is kept small. It is one Go program with a plain HTML, CSS and JavaScript screen inside it.

## Set up

You need Go 1.27 or newer. Nothing else is required.

```bash
git clone https://github.com/rahulkaushal04/hop-on-wifi.git
```

```bash
go test ./...
```

The tests run offline against a stand-in router written in Go, so you do not need any hardware.

To try the screens in a browser against that stand-in, run the demo and open http://127.0.0.1:8766 (user `admin`, password `p@ss word1`). Stop it with Ctrl+C.

```bash
HOPON_DEMO=1 go test ./web -run Demo -timeout 0 -v
```

The files in `web/static/` are built into the program, so restart it after editing them.

## Layout

| Path | What is in it |
|---|---|
| `main.go` | Flags, the listener for this computer, the expiry and address timers |
| `phone.go` | The listener for phones, which follows this computer's home address |
| `passes/` | Creating, expiring and revoking passes; what is saved to disk |
| `router/` | The `Router` interface and one file per router model |
| `web/server.go` | The JSON API, the live-update stream and who may call what |
| `web/pin.go` | Phone PIN, lock-out and sessions |
| `web/static/` | The screen: `index.html`, `app.css`, `app.js`, and the logo |
| `assets/` | The demo recordings, phone screenshots and diagram used by the README |
| `store/` | Small JSON files readable only by their owner, each with a backup copy |

## How a change travels

1. A screen sends `POST /api/<action>`.
2. `web` checks who is asking, then calls `passes.Manager`.
3. `Manager` talks to the router through the `Router` interface and saves the passes.
4. Every open screen is told over `/api/events` to read `/api/state` again.

On a timer, Hop-on also removes passes that are due and compares the rest with the router. That comparison (`Recheck`) never signs in again, because the router allows only one admin session.

The stream carries no data, so what each caller may see is decided in one place.

## Add a router

1. Add `router/<brand>_<model>.go`. `router/airtel_aot5221zy.go` is the example.
2. Implement `Router`:
   - `SlotCount`: how many spare networks the router has, numbered from 1. Read it from the router. `FiveGHz`: whether a slot is on 5 GHz; put the 2.4 GHz slots first, so slot numbers in saved passes keep their meaning.
   - `ReadNetwork`: whether a spare network is on, with its name and key.
   - `WriteNetwork`: switch it on or off. Read it back and return an error unless the router applied it.
3. Return `ErrSession` when the router no longer accepts the session. Never retry a password it refused, because routers lock.
4. Define a `Driver` (model name, how to recognise the sign-in page, how to sign in) and add it to `drivers` in `router/router.go`.
5. Add a test with a stand-in that serves pages like the router's. Do not put real passwords, keys, serial numbers or addresses from your network in the code or tests.

The README describes 2.4 GHz and 5 GHz networks, with a backup timer on 2.4 GHz only. Check that if your model differs.

## Rules that keep people safe

A change that breaks one of these will not be merged.

- The router password is typed only on the computer running Hop-on, kept in memory, and never written to disk or logs.
- Nothing is sent to a router whose certificate differs from the remembered one.
- A pass is never shown as on or off until the router confirms it.
- A network is never switched on before it is written down.
- Revoking asks for confirmation.
- Requests with an unexpected `Host` are refused (this blocks DNS rebinding), and every `POST` needs the `X-Hop-On` header.
- The content security policy stays: no inline scripts or styles, nothing loaded from elsewhere.
- Text from people, such as pass names, goes on the page with `textContent`, never as HTML.
- No cloud, accounts, analytics or browsing data.

## Code style

- Run `gofmt` and `go vet ./...` before sending a change.
- Use names that say what a thing is or does. Methods ending in `Locked` expect the caller to hold the router lock.
- Use comments to explain why the code does something. Exported Go names get a doc comment.
- Add a test for new logic.
- The screens must work at 320px wide, with 200% text, by keyboard, in light and dark, with tap targets of at least 44px.

## Do not break saved data

People already have `passes.json`, `pin.json` and `router-certificate.json` in their config folder. Keep their field names, or convert the old files.
