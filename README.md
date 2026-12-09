<p align="right"><a href="README.fa.md">فارسی</a> · <b>English</b></p>

# F-UI

**F-UI is a web panel for running a proxy server.** It is [S-UI](https://github.com/alireza0/s-ui) — the
sing-box panel by **alireza0** — with six more protocols built in (**mieru**, **Sudoku**,
**TrustTunnel**, **CottenDNS**, **Soar** and a **Telegram proxy**), Iran routing rules in the core, a page of their
own for every client, a redesigned interface, and an installer that can take over an existing S-UI
server without losing anything.

Everything S-UI does, F-UI still does: the same inbounds, clients, traffic limits, subscriptions,
routing, TLS and DNS pages. Your S-UI database works in F-UI as it is.

- [Credits](#credits)
- [What F-UI adds](#what-f-ui-adds)
- [Install](#install)
- [Set up the new protocols](#set-up-the-new-protocols)
- [Iranian sites: direct or blocked](#iranian-sites-direct-or-blocked)
- [Connect: the client's page and Hiddify](#connect-the-clients-page-and-hiddify)
- [Update, back up, roll back](#update-back-up-roll-back)
- [Troubleshooting](#troubleshooting)
- [For developers](#for-developers)

---

## Credits

F-UI exists because of other people's work. Thank you to:

| Project | Author | What F-UI uses | Licence |
|---|---|---|---|
| [S-UI](https://github.com/alireza0/s-ui) and [s-ui-frontend](https://github.com/alireza0/s-ui-frontend) | **alireza0** | The whole panel: backend, database, subscriptions, interface. F-UI is S-UI 1.6.10 with additions. | GPL-3.0 |
| [sing-box](https://github.com/SagerNet/sing-box) | SagerNet | The proxy core inside the panel | GPL-3.0 |
| [hiddify-sing-box](https://github.com/hiddify/hiddify-sing-box), [Hiddify app](https://github.com/hiddify/hiddify-app), [ray2sing](https://github.com/hiddify/ray2sing) | Hiddify | The Sudoku implementation and the TrustTunnel inbound (the same code the Hiddify app runs), and the link formats F-UI writes | GPL-3.0 |
| [mieru](https://github.com/enfein/mieru) | enfein | The mieru server | GPL-3.0 |
| [sing-trusttunnel](https://github.com/xchacha20-poly1305/sing-trusttunnel) ([Hiddify's branch](https://github.com/hiddify/sing-trusttunnel)) | xchacha20-poly1305, Hiddify | The TrustTunnel server (built in from source); the protocol is [TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)'s | GPL-3.0 |
| [CottenDNS](https://github.com/WhiteDNS/CottenDNS) | WhiteDNS | The CottenDNS server (included in `third_party/cottendns`) | MIT |
| [Soar](https://github.com/getlantern/soar) | Lantern | The Soar server | Apache-2.0 |
| [mtg](https://github.com/9seconds/mtg) | 9seconds | The Telegram proxy (MTProto with fake TLS) | MIT |
| [Iran-sing-box-rules](https://github.com/Chocolate4U/Iran-sing-box-rules), [Iran-clash-rules](https://github.com/Chocolate4U/Iran-clash-rules), [Iran-v2ray-rules](https://github.com/Chocolate4U/Iran-v2ray-rules) | Chocolate4U | The lists of Iranian domains and IP ranges, downloaded daily (not included in F-UI) | GPL-3.0 |
| [go-qrcode](https://github.com/skip2/go-qrcode) | skip2 | QR codes on the client's page | MIT |
| [Inter](https://github.com/rsms/inter) | Rasmus Andersson | The panel's typeface, bundled so the panel looks the same on every system | SIL OFL 1.1 |

**If F-UI is useful to you, please support the original developer of S-UI:
[donate.alireza0.dev](https://donate.alireza0.dev).** F-UI would not exist without S-UI.

F-UI is not affiliated with or endorsed by any of these projects. Problems in F-UI should be reported
here, not to them.

---

## What F-UI adds

### Six protocols

| Protocol | What it is | Why it helps | Needs a domain? | How clients connect |
|---|---|---|---|---|
| **mieru** | An encrypted TCP/UDP proxy that does not use TLS | Nothing looks like TLS or a known protocol, so TLS-based blocking does not apply. Every client gets its own login, so traffic is counted per client. Can listen on a port range. An optional traffic pattern (low entropy, printable nonces, padding, TCP splitting) changes how its packets look. | No | `mierus://` link |
| **Sudoku** | A proxy that shapes its bytes to look like low-entropy text, with an optional HTTP mask | Defeats filters that flag random-looking (encrypted) traffic. A fallback address sends anything that is not Sudoku to a real website, so active probes see an ordinary server. Custom byte layouts change its fingerprint. | No | JSON subscription |
| **TrustTunnel** | TCP and UDP carried inside ordinary HTTPS requests (HTTP/2 over TCP or HTTP/3 over QUIC) to your own domain | On the wire it is a browser-like HTTPS session to your site, with no proxy protocol inside TLS to spot. Without a login a visitor gets an ordinary refusal. Every client gets its own login, so traffic is counted per client. | Yes (a certificate for a domain pointing at the server) | `tt://` link (TrustTunnel apps); JSON subscription (Hiddify) |
| **CottenDNS** | A DNS tunnel: traffic travels inside DNS queries through public resolvers | Works when almost everything except DNS is blocked. Speaks the MasterDnsVPN protocol, so the Hiddify app's `masterdns` client connects to it. AES-256-GCM, up to 8 tunnel domains. | Yes (a delegated subdomain) | `masterdns://` link |
| **Soar** | A DNS tunnel with a pinned Ed25519 server key | Same use as CottenDNS; clients verify the server's key, and the app can find working resolvers in your country itself. | Yes (a delegated subdomain) | `soar://` link |
| **Telegram proxy** | MTProto with fake TLS, served by mtg inside the core | Telegram works without any VPN app: the link opens in Telegram itself. The connection looks like HTTPS to a website you choose; anyone without a valid secret (a browser, a scanner, a censor's probe) is handed to that real website. TLS record sizes and traffic timing imitate a real web server, and replayed handshakes are refused. Every client gets its own secret, so traffic is counted per client. | Recommended (your own, pointing at the server) | `https://t.me/proxy` link, opened in Telegram |

### Light on the server

F-UI stays one program with one sing-box core, like S-UI. A protocol costs nothing until an inbound
uses it: nothing listens and nothing runs in the background for protocols you do not use. The added
protocols are built from source into the same program and share the code sing-box already carries
(TrustTunnel uses the same QUIC and HTTP/2 code as Hysteria2 and naive), so the download and memory
use stay close to S-UI's. Options that cost bandwidth say so where you set them (mieru's low entropy
adds 15–100 %, and only for clients that ask for it).

### Iranian sites in the core

On **Rules**, choose what the server does with traffic to Iranian domains and to Iranian IP ranges:
no rule, **direct**, or **block**. Blocking keeps clients from reaching Iranian sites through your
server, which helps keep the server from being identified. Each client can be given its own choice in
its settings. The rules run in sing-box itself, ahead of your other rules, so they apply to every
protocol, every app and every kind of subscription. The lists are Chocolate4U's, downloaded next to
the database and refreshed every day while a rule is on.

### A page for every client

Opening a client's subscription link in a browser shows that client's page instead of the raw
subscription (apps still get the subscription from the same link):

- name, status, data used and left, and the end date (in the Persian calendar in Persian);
- subscription links in three variants — **Iran direct**, **Iran blocked** and **no routing** —
  each with a QR code. The variants carry the routing to the device: rule-sets in the JSON
  (sing-box, Hiddify) and Clash subscriptions, and a routing profile that Happ applies by itself;
- one-tap import buttons for Hiddify, Happ, v2rayNG, Streisand, sing-box and Clash;
- the Telegram proxy with an **Open in Telegram** button;
- every config on its own, with a QR code;
- the apps for Android, iPhone, Windows, macOS and Linux, with download links and steps;
- Persian and English, light and dark, in F-UI's look. The page loads nothing from other sites.

Apps that show a profile's website (Hiddify, Happ) link to this page.

### Port 53 shared by every DNS tunnel

All DNS-tunnel inbounds on a server share UDP and TCP port 53 and are told apart by their domain.
Queries for any other domain go to a fallback you choose (**Other zones go to**), so an existing
**MasterDnsVPN** server keeps working behind F-UI on `127.0.0.1:5300`, with its links unchanged.

DNS tunnels never connect to port 25 (to stop spam), and do not reach private addresses (your
server's local network and the panel itself) unless you turn on **Allow private addresses**.

### A redesigned interface

- A calmer look: floating sidebar grouped into Proxy / Routing / Panel, flat cards with thin borders,
  compact type.
- Light and dark themes, plus five accent colours (in the theme menu at the top right).
- Full Persian translation of everything F-UI adds.
- Help text under each new protocol explaining what to set and how clients connect.

### An installer that respects what you already run

- **Takes over S-UI**: copies its database, so the panel address, login, inbounds, clients and
  subscription links stay the same. S-UI is stopped and disabled, not deleted.
- **Rolls back** to S-UI with one command.
- **Moves MasterDnsVPN behind F-UI** with one command, keeping a backup of its config.
- Frees port 53 from systemd-resolved's stub listener without breaking the server's own DNS.
- Upgrades the database automatically on install and on every start.

---

## Install

**Requirements:** a Linux server (amd64 or arm64) with systemd, root access, and the ports you plan
to use open in the firewall.

### 1. Back up first (recommended)

If S-UI is running: in S-UI open **Home → Backup & Restore → Download Backup** and keep the file.
If MasterDnsVPN is running: `cp /root/server_config.toml /root/server_config.toml.bak`

### 2. Get the files

On the server,

```bash
bash <(curl -fsSL https://github.com/rahaanet2025/f-ui/releases/latest/download/f-ui-install.sh)
```

If the server cannot reach GitHub, download `f-ui-install.sh` and `f-ui-linux-amd64.tar.gz` (or
`arm64`) from the [latest release](../../releases/latest) on your computer, copy both into one folder
on the server, and run:

```bash
cd /root && bash f-ui-install.sh
```

The installer uses an archive placed next to it instead of downloading one.

### 3. What happens

- **S-UI found:** F-UI asks to take it over, copies its database and starts in its place. Open the
  panel at the same address and sign in with the same username and password.
- **Fresh server:** F-UI installs with a new database. Run `f-ui` for the menu (admin login, panel
  address, logs).
- At the end the installer prints the panel address.

### Installer options

| Command | What it does |
|---|---|
| `bash f-ui-install.sh` | Install or upgrade; takes over S-UI if it is installed |
| `bash f-ui-install.sh --yes` | The same, without questions |
| `bash f-ui-install.sh --masterdns-behind` | Move MasterDnsVPN from port 53 to `127.0.0.1:5300` |
| `bash f-ui-install.sh --rollback` | Stop F-UI, start S-UI again, put MasterDnsVPN back on port 53 |
| `bash f-ui-install.sh --uninstall` | Remove F-UI (S-UI and its database are left alone) |
| `bash f-ui-install.sh --version=v1.6.10.4` | Install a specific release |

---

## Set up the new protocols

All six are added from **Inbounds → Add → Type**. After saving, attach clients to the inbound
(in the inbound's **Clients** field, or from the client's own page). Each client's links and
subscriptions then include it.

### mieru

1. **Type:** Mieru. Keep the suggested port or choose one.
2. **Transport:** TCP (works almost everywhere) or UDP (faster where UDP is not throttled).
3. **Extra port range** (optional), for example `30000-30100`: clients spread connections over these
   ports, which makes per-port blocking harder.
4. **Multiplexing (client):** leave on Default unless you know you need another level.
5. Under **Clients**, choose who can use it, and save.
6. Open the port in the firewall, for example `ufw allow 27459/tcp` (use `/udp` if you chose UDP, and
   open the range too if you set one).

Every client gets its own mieru username (the client's name) and password, shown on the client's
**Config** tab.

**Traffic pattern (optional, in the collapsed section of the mieru form).** It changes how mieru's
packets look, against filters that flag random-looking data. Leave fields empty and mieru picks them;
set a **Seed** to make its picks the same on every restart.

- **Nonce:** `Printable text` makes the start of each packet look like ASCII. Costs nothing.
- **Max middle / end padding** and **Split TCP packets:** change packet sizes and timing. Almost free;
  splitting adds a little delay.
- **Low entropy:** hides the encrypted data among padding bits, so it no longer looks random. It costs
  bandwidth (+15 % at 56/64 up to +100 % at 32/64), and the server uses it only for clients that use
  it too: the mieru app does (the `mierus://` link carries the pattern), Hiddify does not yet.

Client and server do not need the same pattern; Hiddify clients keep working whatever you set here.

### Sudoku

1. **Type:** Sudoku. A random **Key** is generated; every client of this inbound uses it.
2. **Encryption:** keep `chacha20-poly1305`.
3. **Traffic look:** `ASCII (looks like text)` is the usual choice.
4. **Min / Max padding:** extra random bytes per packet, in percent. The defaults (10–30) are fine.
5. **HTTP mask** (on by default) wraps the connection in HTTP-looking requests. Leave the mode on
   auto unless your network needs a specific one.
6. **Fallback address** (recommended), for example `127.0.0.1:80` or a website's address: any
   connection that is not Sudoku is sent there, so scanners see a normal web server.
7. **Custom byte layouts** (optional, shown for the entropy traffic looks): 8 letters with two `x`,
   two `p` and four `v`, for example `xpxvvpvv`, or press the dice. Several, separated by commas,
   are used in turn. They change Sudoku's fingerprint; clients get them through the JSON subscription,
   and the server still accepts the default layout while clients refresh.
8. Attach clients, save, and open the port.

Sudoku has no share link format yet, so clients get it through the **JSON subscription**.

### TrustTunnel

TrustTunnel needs a real certificate for a domain that points at this server, like any HTTPS site.

1. Under **TLS**, add a setting for your domain (for example `vpn.example.com`) with its certificate,
   or use the ACME option to get one from Let's Encrypt.
2. **Type:** TrustTunnel. Port **443** is the least suspicious.
3. **Listen on:** `TCP and UDP` (default), `TCP only (HTTP/2)` or `UDP only (HTTP/3)`. Where UDP is
   throttled, TCP is the safe choice; **Clients use HTTP/3** decides which one the links ask for.
4. **HTTP/3 congestion control:** BBR (default) suits most links; Cubic or Reno are gentler.
5. **Anti-DPI in TrustTunnel apps** (optional): asks the TrustTunnel apps to split their TLS hello.
6. Choose the TLS setting from step 1, attach clients, save, and open the port
   (`ufw allow 443/tcp` and `ufw allow 443/udp`).

Each client gets its own login (the client's name and a password, on its **Config** tab). The
TrustTunnel apps (Android, iPhone, macOS and Windows; a command-line client on Linux) import the
`tt://` link from the client's page; the Hiddify app gets TrustTunnel from the JSON subscription.

### DNS records for CottenDNS and Soar

A DNS tunnel needs a **subdomain delegated to your server**. Use a different subdomain for each
tunnel. For example, with `ns1.example.com` already pointing at your server:

| Name | Type | Value |
|---|---|---|
| `ns1.example.com` | A | your server's IP |
| `c.example.com` | NS | `ns1.example.com` |
| `s.example.com` | NS | `ns1.example.com` |

Do **not** proxy these records through Cloudflare (grey cloud, DNS only). Open port 53 for **both**
UDP and TCP:

```bash
ufw allow 53/udp && ufw allow 53/tcp
```

### CottenDNS

1. **Type:** CottenDNS. Port 53 and a 32-character **Encryption key** are filled in for you.
2. **Tunnel domains:** your delegated subdomain, for example `c.example.com` (up to 8).
3. **Resolvers in the link:** `auto` lets the app find working public resolvers. You can list your
   own instead, for example `8.8.8.8, 1.1.1.1`.
4. **Other zones go to:** if another DNS tunnel (such as MasterDnsVPN) runs on this server, put its
   address here, for example `127.0.0.1:5300`. Otherwise leave empty.
5. Optional: **Allowed ports** (for example `80,443`) limits where clients may connect;
   **Max sessions** limits simultaneous tunnels.
6. Attach clients and save.

### Soar

1. **Type:** Soar. Port 53 and a **Private key** are filled in; the **Public key** shown under it is
   what clients pin (it is put in their links for you).
2. **Tunnel domain:** your delegated subdomain, for example `s.example.com`.
3. **Resolvers in the link:** `auto`; **Resolver discovery country:** `ir` (lets the app look for
   resolvers that work from Iran).
4. **Other zones go to:** as for CottenDNS.
5. Attach clients and save.

### Telegram proxy

1. **Type:** MTProto. Port **443** is the least suspicious; any free port works.
2. **Posed-as website (domain):** the site the connection pretends to be. Best: a domain of your own
   whose A record points at this server, for example `www.example.com`. A well-known site you do not
   control also works but is easier to spot (its real IPs are not yours).
3. **Website address / port** (optional): where visitors who are not Telegram are sent. Empty means
   the domain itself on port 443. With your own domain, run a small real website on another port of
   this server (for example nginx with a Let's Encrypt certificate on `127.0.0.1:8443`) and enter
   `127.0.0.1` and `8443`: the server then answers browsers and probes exactly like that website.
4. **Record sizes like a real web server (DRS):** keep on. **Pages to imitate** (optional): one or
   two `https://` pages of that site, which mtg fetches now and then to shape its traffic like it.
5. **Reach Telegram over:** IPv4 first unless your server has good IPv6.
6. Attach clients, save, and open the port (`ufw allow 443/tcp`).

Each client gets its own secret (on the client's **Config** tab) and its own link. The link is not
put in subscriptions, which proxy apps cannot use it from; it is on the client's page with an
**Open in Telegram** button and a QR code, and in the panel's QR dialog. Connections to Telegram go
through sing-box's routing, so a rule that sends traffic out through WARP or another server applies
to them too.

### Keeping MasterDnsVPN working (if you already run it)

MasterDnsVPN and F-UI cannot both listen on port 53, so F-UI listens and passes MasterDnsVPN's
queries on. Do these two steps back to back, because port 53 is unanswered in between:

```bash
bash f-ui-install.sh --masterdns-behind      # MasterDnsVPN moves to 127.0.0.1:5300
```

Then immediately add a CottenDNS or Soar inbound with **Other zones go to** = `127.0.0.1:5300`.
Your existing MasterDnsVPN domain and links keep working unchanged. Test:

```bash
dig @YOUR_SERVER_IP test.r.example.com TXT    # answered by MasterDnsVPN through F-UI
dig @YOUR_SERVER_IP test.c.example.com TXT    # answered by CottenDNS
```

---

## Iranian sites: direct or blocked

1. Open **Rules**. The **Iranian sites and IPs** card is at the top.
2. Set **Iranian domains** and **Iranian IP ranges** to **Direct**, **Block** or **No rule**, and
   save. The core restarts once; the lists download in the background and the rules start working
   as soon as they are in place (**Update lists now** fetches them at once).
3. For a client that needs something else, open the client and set **Iranian sites** to its own
   choice (**As the server** follows the card). Sudoku and the DNS tunnels share one key for all
   clients, so only the server-wide choice applies to them.

The server needs to reach `raw.githubusercontent.com` or `cdn.jsdelivr.net` to download the lists.

On the user's side, the client's page offers the **Iran direct** subscription: Iranian sites then
open on the device without going through the server at all (JSON and Clash subscriptions carry the
rules; Happ gets them as a routing profile; in other apps use their own Iran routing setting).

---

## Connect: the client's page and Hiddify

- **The client's page (easiest):** in the client list open the QR dialog and press **Client's page**,
  or send the client their subscription link: opened in a browser it shows the page, with one-tap
  import buttons, QR codes, the Telegram proxy and instructions for every system.
- **Subscription (recommended):** copy the client's **JSON subscription** link from the client's
  QR code dialog (the QR icon in the Clients list) and add it in Hiddify (**+** → paste). It carries every protocol, including Sudoku and TrustTunnel.
  After changing inbounds, refresh the profile in Hiddify.
- **Single links:** each client's page lists a `mierus://`, `masterdns://` or `soar://` link per
  inbound. Copy one into Hiddify. TrustTunnel's `tt://` link is for the TrustTunnel apps.
- The normal (base64) subscription carries mieru, TrustTunnel, CottenDNS and Soar links (apps skip
  the ones they cannot read). The Clash subscription skips the new protocols, because Clash has no
  equivalent outbounds.

DNS tunnels are much slower than the other protocols. Use them when the others are blocked.

---

## Update, back up, roll back

- **Update:** run the install command again (or copy the new files from the
  [latest release](../../releases/latest) and run `bash f-ui-install.sh`). The database is backed up first to
  `/usr/local/f-ui/db/f-ui.db.before-<version>`.
- **Back up / restore:** **Home → Backup & Restore**. A backup from S-UI can be restored into F-UI;
  it is upgraded automatically and every client gets mieru and TrustTunnel logins. The database being replaced is
  kept next to it as `f-ui.db.backup-<date>`.
- **Roll back to S-UI:** `bash f-ui-install.sh --rollback`.

| What | Where |
|---|---|
| Program | `/usr/local/f-ui/sui` |
| Database | `/usr/local/f-ui/db/f-ui.db` |
| Service | `f-ui.service` (`systemctl status f-ui`, `journalctl -u f-ui -f`) |
| Menu | `f-ui` |
| Installer state and MasterDnsVPN backup | `/etc/f-ui/` |

---

## Troubleshooting

| Symptom | Fix |
|---|---|
| Saving a mieru inbound fails with `converting NULL to string` | Clients copied from S-UI have no mieru login yet. Fixed in current releases; on an older one run `/usr/local/f-ui/sui migrate && systemctl restart f-ui`. |
| Hiddify: `initialize outbound/masterdns…: resolvers "auto" … needs smart_pool` | Fixed in current releases (the JSON subscription turns the pool on). Refresh the subscription in Hiddify. |
| A DNS-tunnel inbound will not start | Something else holds port 53: `ss -lunp 'sport = :53'`. For MasterDnsVPN run `--masterdns-behind`; the installer frees systemd-resolved's stub itself. |
| DNS tunnel connects but no traffic | Check the NS record with `dig NS c.example.com`, make sure the records are not proxied, and that TCP **and** UDP 53 are open. |
| The panel's own update button finds nothing | Use the installer to update; releases may keep the same version number. |
| Iran rules saved but not working | On **Rules**, check that both lists show a date. If not, press **Update lists now** and look at the error under it: the server must reach `raw.githubusercontent.com` or `cdn.jsdelivr.net`. |
| TrustTunnel inbound will not save or start | It needs a TLS setting; choose one under **TLS** on the inbound. `journalctl -u f-ui -n 50` shows the reason if the certificate cannot be read. |
| TrustTunnel app or Hiddify cannot connect | The certificate must be valid for the domain clients connect to (or turn on *insecure* in the TLS setting's client part for a self-signed one). For HTTP/3, UDP must be open on the port; switch **Listen on** to TCP if UDP is blocked. |
| mieru: saving fails with `traffic pattern` | A value is out of range (nonce bytes 0–12, padding 0–255, pause 0–100 ms). Correct it or clear the field. |
| Telegram proxy link does nothing | Open it on a device with Telegram installed. If Telegram shows the proxy as unavailable, check the port is open and the client is attached to the MTProto inbound; check the server's clock (fake TLS refuses clients whose time is far off). |

Logs: `journalctl -u f-ui -n 100 --no-pager`.

---

## For developers

This repository holds only F-UI's own work. The full source is assembled from upstream at the commits
pinned in [`UPSTREAM`](UPSTREAM):

| Path | What |
|---|---|
| `UPSTREAM` | S-UI, S-UI frontend, hiddify-sing-box (Sudoku), Hiddify's sing-trusttunnel and CottenDNS commits, and the Inter font package |
| `fui/` | Files F-UI adds or replaces, at their place in the tree |
| `patches/*.patch` | F-UI's edits to upstream files, applied in name order |
| `i18n/en.block`, `i18n/fa.block` | F-UI's interface strings in English and Persian |
| `scripts/assemble.sh` | Fetches upstream, renames S-UI to F-UI, copies `fui/`, applies the patches |
| `scripts/ci.sh` | Assembles, tests and builds for linux amd64 and arm64 |

```bash
scripts/assemble.sh      # full source in ./src
```

Every push to `main` (and to `dev`, which builds and tests without releasing) builds on GitHub Actions. The build log is published on the
[`ci-logs`](../../tree/ci-logs) branch (`ci.log`, `STATUS`), and every successful build refreshes the
release named after the version with `f-ui-linux-amd64.tar.gz`, `f-ui-linux-arm64.tar.gz`,
`SHA256SUMS` and `f-ui-install.sh`.

The Go module path stays `github.com/alireza0/s-ui`, so following S-UI means moving `SUI_COMMIT`
and refreshing the patches. S-UI's original README is kept in the built source as `README.s-ui.md`.

**Licence:** GPL-3.0, like S-UI. Included components keep their own licences (see [Credits](#credits)).
