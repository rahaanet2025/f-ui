<p align="right"><a href="README.fa.md">فارسی</a> · <b>English</b></p>

# F-UI

**F-UI is a web panel for running a proxy server.** It is [S-UI](https://github.com/alireza0/s-ui) — the
sing-box panel by **alireza0** — with four more protocols built in (**mieru**, **Sudoku**,
**CottenDNS** and **Soar**), a redesigned interface, and an installer that can take over an existing
S-UI server without losing anything.

Everything S-UI does, F-UI still does: the same inbounds, clients, traffic limits, subscriptions,
routing, TLS and DNS pages. Your S-UI database works in F-UI as it is.

- [Credits](#credits)
- [What F-UI adds](#what-f-ui-adds)
- [Install](#install)
- [Set up the new protocols](#set-up-the-new-protocols)
- [Connect with Hiddify](#connect-with-hiddify)
- [Update, back up, roll back](#update-back-up-roll-back)
- [Troubleshooting](#troubleshooting)
- [For developers](#for-developers)
- [Changelog](#changelog)

---

## Credits

F-UI exists because of other people's work. Thank you to:

| Project | Author | What F-UI uses | Licence |
|---|---|---|---|
| [S-UI](https://github.com/alireza0/s-ui) and [s-ui-frontend](https://github.com/alireza0/s-ui-frontend) | **alireza0** | The whole panel: backend, database, subscriptions, interface. F-UI is S-UI 1.6.10 with additions. | GPL-3.0 |
| [sing-box](https://github.com/SagerNet/sing-box) | SagerNet | The proxy core inside the panel | GPL-3.0 |
| [hiddify-sing-box](https://github.com/hiddify/hiddify-sing-box), [Hiddify app](https://github.com/hiddify/hiddify-app), [ray2sing](https://github.com/hiddify/ray2sing) | Hiddify | The Sudoku implementation (the same code the Hiddify app runs), and the link formats F-UI writes | GPL-3.0 |
| [mieru](https://github.com/enfein/mieru) | enfein | The mieru server | GPL-3.0 |
| [CottenDNS](https://github.com/WhiteDNS/CottenDNS) | WhiteDNS | The CottenDNS server (included in `third_party/cottendns`) | MIT |
| [Soar](https://github.com/getlantern/soar) | Lantern | The Soar server | Apache-2.0 |
| [Inter](https://github.com/rsms/inter) | Rasmus Andersson | The panel's typeface, bundled so the panel looks the same on every system | SIL OFL 1.1 |

**If F-UI is useful to you, please support the original developer of S-UI:
[donate.alireza0.dev](https://donate.alireza0.dev).** F-UI would not exist without S-UI.

F-UI is not affiliated with or endorsed by any of these projects. Problems in F-UI should be reported
here, not to them.

---

## What F-UI adds

### Four protocols

| Protocol | What it is | Why it helps | Needs a domain? | Hiddify import |
|---|---|---|---|---|
| **mieru** | An encrypted TCP/UDP proxy that does not use TLS | Nothing looks like TLS or a known protocol, so TLS-based blocking does not apply. Every client gets its own login, so traffic is counted per client. Can listen on a port range. | No | `mierus://` link |
| **Sudoku** | A proxy that shapes its bytes to look like low-entropy text, with an optional HTTP mask | Defeats filters that flag random-looking (encrypted) traffic. A fallback address sends anything that is not Sudoku to a real website, so active probes see an ordinary server. | No | JSON subscription |
| **CottenDNS** | A DNS tunnel: traffic travels inside DNS queries through public resolvers | Works when almost everything except DNS is blocked. Speaks the MasterDnsVPN protocol, so the Hiddify app's `masterdns` client connects to it. AES-256-GCM, up to 8 tunnel domains. | Yes (a delegated subdomain) | `masterdns://` link |
| **Soar** | A DNS tunnel with a pinned Ed25519 server key | Same use as CottenDNS; clients verify the server's key, and the app can find working resolvers in your country itself. | Yes (a delegated subdomain) | `soar://` link |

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

On the server, run (replace `OWNER` with the name of the account this repository belongs to, shown
at the top of this page):

```bash
bash <(curl -fsSL https://github.com/OWNER/f-ui/releases/latest/download/f-ui-install.sh)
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
| `bash f-ui-install.sh --version=v1.6.10.2` | Install a specific release |

---

## Set up the new protocols

All four are added from **Inbounds → Add → Type**. After saving, attach clients to the inbound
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

### Sudoku

1. **Type:** Sudoku. A random **Key** is generated; every client of this inbound uses it.
2. **Encryption:** keep `chacha20-poly1305`.
3. **Traffic look:** `ASCII (looks like text)` is the usual choice.
4. **Min / Max padding:** extra random bytes per packet, in percent. The defaults (10–30) are fine.
5. **HTTP mask** (on by default) wraps the connection in HTTP-looking requests. Leave the mode on
   auto unless your network needs a specific one.
6. **Fallback address** (recommended), for example `127.0.0.1:80` or a website's address: any
   connection that is not Sudoku is sent there, so scanners see a normal web server.
7. Attach clients, save, and open the port.

Sudoku has no share link format yet, so clients get it through the **JSON subscription**.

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

## Connect with Hiddify

- **Subscription (recommended):** copy the client's **JSON subscription** link from the client's
  QR code dialog (the QR icon in the Clients list) and add it in Hiddify (**+** → paste). It carries every protocol, including Sudoku.
  After changing inbounds, refresh the profile in Hiddify.
- **Single links:** each client's page lists a `mierus://`, `masterdns://` or `soar://` link per
  inbound. Copy one into Hiddify.
- The normal (base64) subscription carries mieru, CottenDNS and Soar links. The Clash subscription
  skips the new protocols, because Clash has no equivalent outbounds.

DNS tunnels are much slower than the other protocols. Use them when the others are blocked.

---

## Update, back up, roll back

- **Update:** run the install command again (or copy the new files from the
  [latest release](../../releases/latest) and run `bash f-ui-install.sh`). The database is backed up first to
  `/usr/local/f-ui/db/f-ui.db.before-<version>`.
- **Back up / restore:** **Home → Backup & Restore**. A backup from S-UI can be restored into F-UI;
  it is upgraded automatically and every client gets a mieru login. The database being replaced is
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

Logs: `journalctl -u f-ui -n 100 --no-pager`.

---

## For developers

This repository holds only F-UI's own work. The full source is assembled from upstream at the commits
pinned in [`UPSTREAM`](UPSTREAM):

| Path | What |
|---|---|
| `UPSTREAM` | S-UI, S-UI frontend, hiddify-sing-box (Sudoku) and CottenDNS commits, and the Inter font package |
| `fui/` | Files F-UI adds or replaces, at their place in the tree |
| `patches/fui.patch` | F-UI's edits to upstream files |
| `i18n/en.block`, `i18n/fa.block` | F-UI's interface strings in English and Persian |
| `scripts/assemble.sh` | Fetches upstream, renames S-UI to F-UI, copies `fui/`, applies the patch |
| `scripts/ci.sh` | Assembles, tests and builds for linux amd64 and arm64 |

```bash
scripts/assemble.sh      # full source in ./src
```

Every push to `main` builds on GitHub Actions. The build log is published on the
[`ci-logs`](../../tree/ci-logs) branch (`ci.log`, `STATUS`), and every successful build refreshes the
release named after the version with `f-ui-linux-amd64.tar.gz`, `f-ui-linux-arm64.tar.gz`,
`SHA256SUMS` and `f-ui-install.sh`.

The Go module path stays `github.com/alireza0/s-ui`, so following S-UI means moving `SUI_COMMIT`
and refreshing the patch. S-UI's original README is kept in the built source as `README.s-ui.md`.

**Licence:** GPL-3.0, like S-UI. Included components keep their own licences (see [Credits](#credits)).

---

## Changelog

**v1.6.10.2**

- The panel bundles its own typeface (Inter for Latin, Vazirmatn for Persian), so text in fields,
  chips and buttons sits centred the same way on Windows, macOS and Linux.
- The browser tab and the sidebar no longer show the server's address, and the DNS-tunnel help
  text uses example domains instead of your own, so screenshots of the panel reveal nothing.
- Login page: the language box lines up with the other fields; focused fields no longer show a
  second frame inside them.
- Clearer Persian wording for F-UI's settings, and a Persian README that reads right to left on
  GitHub.

**v1.6.10.1** (based on S-UI 1.6.10)

- mieru, Sudoku, CottenDNS and Soar inbounds; shared port 53 with a fallback for other zones.
- Redesigned interface with accent colours; Persian strings for everything new.
- Installer with S-UI takeover, rollback and MasterDnsVPN handover.
- The database is upgraded on every start, so clients copied from S-UI get their mieru login.
- CottenDNS in the JSON subscription turns on Hiddify's resolver pool, so `resolvers: auto` works.
- Forms no longer overlap: field labels, stacked fields, section cards and "off" switches in dark
  mode are laid out and visible properly.
