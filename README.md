# TSUNAMI — V0.0.1 BETA [EN]

**Stress testing from the terminal:** websites, internet connections, Minecraft servers and any TCP/UDP services.
20 methods — from the weakest to the strongest, distributed load across connected PCs.
Interface in **English and Russian** — the language is chosen at first launch (switch later in `[8] → [5]`).

Русская версия: см. [README.ru.md](README.ru.md)

## Author

| | |
|---|---|
| **Author** | **@uf0rs** |
| **Telegram channel** | **@HSIIHprime** |
| **Website** | https://uf0rs.studio/ |
| **GitHub** | https://github.com/uf0rs |

## Installation (Windows)

1. Download **TSUNAMI-win64.zip** from [Releases](../../releases) (RU or EN build — the software is identical).
2. Unpack to any folder.
3. Open a **new** terminal (CMD/PowerShell) and type:

```
uf0rs.stres
```

The command is installed **automatically on first launch** (copy into `%LOCALAPPDATA%\uf0rs\bin`, user PATH, no admin rights needed). If automatic setup failed — in the app: `[8] Settings → [2]`.

First launch: **language choice** (EN/RU) → user agreement (once).

## Free edition (FREE)

Download **TSUNAMI-free-win64.zip** from [Releases](../../releases) — the cut-down free build:

| Limit | FREE | Full |
|---|---|---|
| Methods | power ≤ 3★ only (7 of 20) | all 20 |
| Threads per PC | ≤ 100 | up to 1000 |
| Test duration | ≤ 60 sec | unlimited |
| RPS | ≤ 500 | unlimited |
| PC cluster (agents) | — | unlimited |

Every FREE launch opens the **author's Telegram channel [@uf0rs](https://t.me/uf0rs)** — full version and updates live there. Limits are enforced in the launch core and cannot be bypassed.

## Features

- **One-command launch** — `uf0rs.stres` from any terminal on the PC.
- **Mouse and keyboard** — hover highlights an item, click = select; arrows ↑/↓ + Enter; a **“← Back” button on every screen**, the wizard can step back at any point. Partial redraws — no flicker.
- **Two languages** — English and Russian, chosen at first launch + a switch in settings.
- **Heavy defaults** — up to **1000 threads** per PC: Slowloris ×1000, TCP Connect ×1000, GET/POST ×512 without keep-alive, UDP ×500, Minecraft Login/Join ×1000.
- **Minecraft DoS/DDoS — any version**: presets 1.8 → 26.3 **plus a custom protocol number** (fits any version). In the wizard you set the number of “players” and the version — that many unique nicknames join the server from each PC, and the “N × PCs = total” total is shown before start. Dropped sessions are replaced with fresh ones. Requires an offline-mode server.
- **Living bots**: the accounts don’t just stand on the server — they **run, jump and chat** (protocol 26.3/777; behavior disables itself on older versions). The “server sees N” counter shows the real online count.
- **Agent on a second PC**: first run shows a single “Install?” window, then everything is silent: copy into `%APPDATA%`, **autostart**, a “ding” sound, **the source file deletes itself** (clean desktop). “Remove PC” in the app = full uninstall (autostart + file).
- **Sounds**: on agent start, on PC connect and on test finish.
- **Live speed graph** in monitoring + a **report** after every test (`reports\`), view the last report in `[8] → [4]`.
- **Target check** before a test (HTTP status/latency, Minecraft version and online, port openness), **repeat last test** in one click — with a target check as well.
- **Error causes** — the hints show *why* errors happen (offline? no ports? protection?).

## Building from source

Requires [Go](https://go.dev/dl/).

```powershell
powershell -ExecutionPolicy Bypass -File build.ps1
```

Builds `dist\hub.exe` (agent embedded), `agent.exe`, test servers `fakemc`/`fakeweb`, the `mcprobe` diagnostic tool and **immediately installs the `uf0rs.stres` command** into `%LOCALAPPDATA%\uf0rs\bin` (user PATH, no admin).

## Usage

1. Open a **new** terminal → `uf0rs.stres` (or `dist\hub.exe`) — language choice and agreement (once each).
2. **[6] Create agent.exe** → copy it to another PC → run it (no window, just a sound) — the PC appears in `[1]` as `1PC`, `2PC`…
3. **[7] Methods** — enter a number for a detailed “what it does / how it works / what it checks”.
4. **[2] Targets** — a site or server.
5. **[3] Start test** — target → method → (for Minecraft: **server version**) → parameters → PCs → confirm. “Back” from any step.
6. **[5] Monitoring** — live stats, cause hints, speed graph; a report after the test.
7. **[8] Settings** — firewall, `uf0rs.stres` command, reports, **language**.

## Test servers (for debugging)

```powershell
dist\fakemc.exe    # fake Minecraft: 25566 (1.16.5), 25567 (1.20.4), UDP 25568
dist\fakeweb.exe   # HTTP :18080 and HTTPS :18443 (self-signed certificate)
dist\mcprobe.exe host:port      # ping + trial login on a server
dist\mcprobe.exe -join host:port 777 30   # full join with a log (diagnostics)
```

## Methods (weakest to strongest)

| # | Method | Class | Power |
|---|--------|-------|-------|
| 1 | HTTP Ping | WEB | ★☆☆☆☆ |
| 2 | GET Lite (10 RPS) | WEB | ★☆☆☆☆ |
| 3 | GET Medium (100 RPS) | WEB | ★★☆☆☆ |
| 4 | GET Hard (1000 RPS) | WEB | ★★★☆☆ |
| 5 | GET Maximum (no limit, 512 threads) | WEB | ★★★★☆ |
| 6 | POST Maximum | WEB | ★★★★☆ |
| 7 | Multi-Path (cache bypass) | WEB | ★★★★☆ |
| 8 | Header Flood (120 headers) | WEB | ★★★★☆ |
| 9 | TLS Handshake Flood (512) | WEB | ★★★★★ |
| 10 | Slowloris (1000 connections) | WEB | ★★★★★ |
| 11 | Slow Body (600) | WEB | ★★★★★ |
| 12 | Slow Read (400) | WEB | ★★★★★ |
| 13 | Chunked Stream (600) | WEB | ★★★★★ |
| 14 | TCP Connect (1000) | NET | ★★☆☆☆ |
| 15 | TCP Data Flood (512 × 16 KB) | NET | ★★★★☆ |
| 16 | UDP Flood (500 × 4 KB) | NET | ★★★★☆ |
| 17 | Minecraft DoS/DDoS: Ping | MC | ★☆☆☆☆ |
| 18 | Minecraft DoS/DDoS: Status | MC | ★★☆☆☆ |
| 19 | Minecraft DoS/DDoS: Login | MC | ★★★★☆ |
| 20 | Minecraft DoS/DDoS: Join (players) | MC | ★★★★★ |

## What the errors mean (why “1000/1000”?)

The monitoring hints show the **cause** of errors:

| Cause in hints | What it means | What to do |
|---|---|---|
| `connection refused — server offline or IP banned` | Server not running / asleep / banned you | Start the server, wait, change IP |
| `timeout — port filtered or network` | Port firewalled or the server doesn’t answer | Check the port, host address |
| `connection reset — server/proxy protection kicked in` | Server/proxy drops connections (protection, restart) | Often means the protection is holding the load |
| `no free ports on this PC — wait 1-3 minutes` | **Your PC ran out of local ports** (TIME_WAIT after the first attack) | Wait 1-3 minutes between attacks |
| `server closed the connection` (EOF) | Server ended the session itself (kick, overflow) | Read the kick text above in the hints |

**Most often “1000/1000” after a first successful attack** means either “no free ports”
(Windows holds sockets for up to 1-3 minutes after an intense attack) or the server went to
sleep/restarted (e.g. Aternos sleeps: “This server is offline”). Repeating a test **checks the
target first** and warns if it doesn’t respond.

## Testing behind Cloudflare: the official path

TSUNAMI **does not implement and will not implement** hostile Cloudflare bypass methods
(IP-spoofed flood, Turnstile bypass etc.) — that is an attack on someone else’s infrastructure
and it is not needed for legitimate load testing.

If the site is **yours** and you want to run load **through** Cloudflare, use Cloudflare’s own
official mechanisms:

1. **IP Allowlist (WAF)** — in the Cloudflare dashboard: Security → WAF → IP Access Rules, add
   your test PC’s IP with action “Allow”. Traffic from that IP goes past the protection.
2. **Bypass token** — Cloudflare supports excluding requests by a secret header (e.g. for API
   integrations): create a rule that passes requests carrying your token, and add that header
   to the HTTP methods (Headers).
3. **Official load testing** — Cloudflare has partner load-testing programs: contact support in
   advance if you plan heavy load.
4. **Origin-directed test** — test the origin server directly (IP/domain without proxy,
   “DNS only” mode), bypassing the CDN. This measures your server, not the perimeter.

This approach works and stays legal: you test **your own** infrastructure from **your own** IP,
and Cloudflare itself decides what to pass.

## Legal notice

TSUNAMI is a **load testing** tool. Use it **only** against systems you own, or where you have
the owner’s **explicit permission**. Unauthorized load against third-party servers violates
the law and hosting provider rules. The author is not responsible for use in violation of
these rules.

---

**V0.0.1 BETA** · Author: **@uf0rs** · Telegram: **@HSIIHprime** · https://uf0rs.studio/ · https://github.com/uf0rs
