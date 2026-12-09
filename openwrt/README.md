# dongie-ims on OpenWrt + LuCI

This directory packages [dongie-ims](../../README.md) for OpenWrt and adds a
small LuCI application:

```
browser ──HTTP──> uhttpd ──CGI──> /www/cgi-bin/dongie ──unix──> /run/dongie-ims/api.sock
                    │                    │                              │
                    │                    └─ validates the LuCI cookie   └─ dongie-ims
                    └─ /cgi-bin/luci (session manager, ubus)
```

* `dongie-cgi/` — Go CGI shim. Proxies `/v1/*` and `/meta` to the daemon's
  unix socket, preserves the upstream `Content-Type` and the query string,
  and requires a valid LuCI session.
* `dongie-ims/` — OpenWrt package for the daemon, the CGI binary, UCI defaults
  and the procd init script.
* `luci-app-dongie-ims/` — LuCI JS application with **Services → Dongie IMS →
  Phone** and **Settings**, and the standalone Catppuccin page at
  `/www/dongie.html`.

## LuCI authentication

LuCI stores its rpcd session token in a cookie (`sysauth_https` on HTTPS,
`sysauth_http` otherwise; older themes also set `sysauth`). The CGI shim reads
`HTTP_COOKIE`, picks the first present cookie in that order, and validates it
with:

```sh
ubus call session get '{"ubus_rpc_session":"<token>"}'
```

A live session returns the same token under `values.ubus_rpc_session`; the CGI
accepts that and rejects everything else with:

```http
Status: 401
Content-Type: application/json

{"error":"authentication required"}
```

`/dongie.html` detects the 401 and shows a red banner linking to
`/cgi-bin/luci`.

Set `DONGIE_CGI_NO_AUTH=1` in the CGI environment to bypass the check for
non-LuCI setups or tests. Do not leave it set on a LuCI image: the daemon API
can place calls and delete voicemail.

The shim only uses the cookie for authentication; it does not enforce CSRF
tokens. The phone page is same-origin with LuCI and is not intended to be
exposed to untrusted origins.

## UCI configuration

`/etc/config/dongie-ims` is the source of truth. On every start the init
script validates it, writes the runtime files the daemon reads, and execs
`dongie-ims`:

| UCI | Default | Runtime effect |
|---|---|---|
| `dongie-ims.main.enabled` | `0` | start the service |
| `dongie-ims.main.mode` | `vowifi` | `vowifi`, `volte`, `volte+vowifi`, `vowifi+volte`; written to `/etc/dongie-ims/ims-mode` |
| `dongie-ims.main.qmi` | `/dev/wwan0qmi0` | `-qmi` |
| `dongie-ims.main.imei` | empty | `-imei` when set, else ModemManager |
| `dongie-ims.main.volte_iface` | `wwan1` | interface checked/moved out of netns `null` before start |
| `dongie-ims.main.volte_mux_id` | `1` | bam-dmux channel, and the default `wwan<mux_id>` interface |
| `dongie-ims.main.volte_pdn_type` | `ipv4v6` | `-volte-pdn-type` |
| `dongie-ims.main.bridge_allow` | tailnet / hotspot / USB CIDRs | WebRTC media allowlist (see limitation below) |
| `dongie-ims.main.sip_allow` | tailnet / hotspot / USB CIDRs | SIP peer allowlist (see limitation below) |
| `dongie-ims.main.on_call` | `ring` | `-on-call` (`ring` or `reject`) |
| `dongie-ims.main.log_level` | `info` | `-log-level` |
| `dongie-ims.voicemail.mode` | `off` | `off`, `delay`, `now`; written to `ims-voicemail.json` |
| `dongie-ims.voicemail.delay_secs` | `20` | ring delay, clamped 1–120 |
| `dongie-ims.voicemail.greeting` | `beep` | `none`, `beep`, `modem`, `fax`, `file` |
| `dongie-ims.voicemail.max_secs` | `120` | maximum recording, clamped 10–300 |
| `dongie-ims.voicemail.persist` | `0` | flash under `/etc/dongie-ims/voicemail` instead of RAM |
| `dongie-ims.voicemail.unknown_only` | `0` | skip calls from contacts |
| `dongie-ims.sip.enabled` | `0` | written to `ims-sip.json` |
| `dongie-ims.sip.port` | `5060` | written to `ims-sip.json` |

Generated files (all in `/etc/dongie-ims`, persistent because `/var` is tmpfs
on OpenWrt):

* `ims-mode` — access mode read by the daemon's `-mode-file`
* `ims-voicemail.json` — the voicemail settings above
* `ims-sip.json` — `enabled`, `port` and `accounts` (see limitation below)
* `ims-greeting.wav` — optional greeting for `greeting=file`
* `voicemail/` — recordings when `persist=1`
* `carriers.json` — optional carrier profile override

The daemon's memory limits are set by procd:
`GOMEMLIMIT=40MiB GOGC=50`, `respawn 3600 5 0`.

### Known limitations of this packaging

* `bridge_allow` and `sip_allow` are exposed as the documented policy lists,
  but dongie-ims currently compiles its WebRTC and SIP allowlists into the
  binary. The defaults here mirror that list; changing them in UCI does not
  change the daemon's filter. Rebuild the daemon to change enforcement.
* `volte_iface` is prepared by the init script, but the daemon currently
  expects `wwan1` for its DATA6_CNTL path. Keep the default unless you also
  build a daemon with a matching interface.
* The SIP `accounts` array is not managed by the LuCI form. The init script
  writes an empty array, so the registrar accepts no logins until accounts are
  added to `/etc/dongie-ims/ims-sip.json` (`{"user":"...","ha1":"..."}` where
  `ha1` is hex MD5 of `user:dongie:password`). Do not edit while the service
  is running; the next start rewrites the file.

## Building

The package Makefile fetches the dongie-ims repository, runs
`scripts/vendor.sh` (to vendor dependencies and apply `patches/`), then builds
both binaries from the same checkout. `PKG_SOURCE_VERSION` is currently the
`feat/openwrt-luci` branch; pin it to a commit for a reproducible release.

In an OpenWrt buildroot or SDK:

```sh
# from the root of the buildroot
ln -s /path/to/dongie-ims/openwrt/dongie-ims package/dongie-ims
ln -s /path/to/dongie-ims/openwrt/luci-app-dongie-ims package/luci-app-dongie-ims
./scripts/feeds update -a
./scripts/feeds install luci-base
make menuconfig      # Network -> Telephony -> dongie-ims
                     # LuCI -> Applications -> luci-app-dongie-ims
make package/dongie-ims/compile package/luci-app-dongie-ims/compile V=s
make package/index
```

`PKG_BUILD_DEPENDS` pulls the Go host toolchain and `patch`; the target needs
`modemmanager` (`mmcli`), `qmi-utils` (`qmicli`), `ip-full` and `ca-bundle`.
The package is restricted to `TARGET_msm89xx`, the MSM8916 sticks dongie-ims
supports.

The CGI is a separate Go module (`openwrt/dongie-cgi`, standard library only).
It can be built and tested without OpenWrt:

```sh
cd openwrt/dongie-cgi
go test -v ./...
go vet ./...
```

## Installing

```sh
opkg install dongie-ims luci-app-dongie-ims
uci set dongie-ims.main.enabled='1'
uci commit dongie-ims
/etc/init.d/dongie-ims enable
/etc/init.d/dongie-ims start
```

Installed paths:

| Path | |
|---|---|
| `/usr/bin/dongie-ims` | daemon |
| `/www/cgi-bin/dongie` | authenticated CGI shim (CGO-free) |
| `/etc/config/dongie-ims` | UCI configuration |
| `/etc/init.d/dongie-ims` | procd init script |
| `/etc/dongie-ims/` | generated runtime/config files |
| `/www/dongie.html` | standalone phone UI |
| LuCI menu/ACL/view files | under `/usr/share/luci`, `/usr/share/rpcd/acl.d`, `/usr/lib/lua/luci` equivalents |

The init script creates the `dongie` group if missing so the daemon can chown
its socket to `root:dongie`; the CGI runs as the uhttpd user/root and connects
to the socket directly.

The Phone tab loads `/dongie.html` in a full-height iframe. The daemon's
WebRTC peer connection lives in that page, so use **Pop out in new tab ↗**
before leaving the LuCI page during a call. Open the UI over HTTPS (or
localhost) or the browser will refuse microphone access; on a tailnet,
`tailscale serve --bg --https=443 http://<stick>:80` is one option.

Check the daemon without LuCI:

```sh
curl --unix-socket /run/dongie-ims/api.sock http://localhost/v1/status
```
