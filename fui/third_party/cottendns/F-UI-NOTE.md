# CottenDNS inside F-UI

This is CottenDNS (https://github.com/WhiteDNS/CottenDNS, MIT, see LICENSE and
THIRD_PARTY_NOTICES.md) at the commit in UPSTREAM_COMMIT. F-UI only builds its
`server` package, which embeds a CottenDNS account behind F-UI's shared DNS
listener. go.mod is trimmed to what that package needs, so the module's command
line programs are not built from this copy.
