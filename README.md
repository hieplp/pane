# pane

Serve one directory tree, one file, or several mockup folders read-only over HTTP on
your tailnet, so HTML written inside code-server can be opened in a real browser on
another device.

## Build and run

Install once, then serve the folder you are in. [INSTALL.md](INSTALL.md) has the
step-by-step version, including PATH setup, upgrades, and uninstalling.

```sh
go build -o ~/.local/bin/pane
cd ~/project/thing
pane
```

`pane` takes at most one path. `pane ~/other/thing` serves another folder,
`pane report.html` serves just that file, and with no path it serves the current
directory and prints its absolute path at startup. Check that line before you
share the URL. `pane mock` is the exception: it takes one or more directories and
serves them together.

The default binds every interface (`0.0.0.0:8090`), so it answers on the host's
tailnet address and on loopback. `-addr` overrides the address and may go before or
after the path. Ctrl-C or SIGTERM shuts down within 5s; a second Ctrl-C stops at
once. Startup prints the URL to open:

```sh
● pane is running
  serving  /home/you/project/thing
  url      http://100.79.39.117:8090/
  pid      4242
```

On a terminal the dot is green and the labels are dim. Piped output stays plain, and
so does any output with `NO_COLOR` set.

- A **directory** is served as a tree: `/` returns its `index.html` when that file
  exists, and a **listing** otherwise.
- A **file** is served at `/` and under its own name, and is re-read on every
  request, so a regenerated file needs no restart and no copy. Nothing else is
  exposed, so a page that loads `style.css` or an image by relative path needs
  directory mode.

`pane help` lists the commands, and `pane -h` prints the same text to stdout.

## What a URL serves

- A **served file** answers `/` and its own name. Every other path is `404`.
- `/` and `/sub/` serve that directory's `index.html` when it exists, and a
  **listing** otherwise.
- `/sub/index.html` redirects to `/sub/`, so relative URLs resolve the same either
  way.
- HTML, CSS, JavaScript and common image types keep their browser `Content-Type`.
- `.md` and extensions pane does not recognise are served as `text/plain` with
  `X-Content-Type-Options: nosniff`, so a file that happens to contain HTML cannot
  run as a page. Real `.html` files still render.
- `Range` requests get `206` with exactly the requested bytes, and
  `If-Modified-Since` is honoured, so seeking works and an unchanged reload is
  cheap.
- A **hidden entry** (a name starting with `.`) is never served or listed under its
  own name.
- An **escape** (a request path or symlink resolving outside the **served root**) is
  answered exactly like a missing file: `404`.

## Serve several mockup folders

`pane mock` serves one or more directories under one listening port, each at
`/<base-name>/`, where the base name is the name of the directory's absolute path.
Mounts appear in argument order:

```sh
pane mock ~/project/checkout ~/project/settings
# /checkout/  and  /settings/
```

- `GET /` returns a generated HTML page (`text/html`) linking every mount as
  `/<name>/`. `GET /<name>` without the trailing slash is a `301` to `/<name>/`.
- Inside a mount, pane behaves exactly as it does on a directory: `index.html`
  when present, a **listing** otherwise, hidden entries and escapes `404`, and
  `Range` requests served.
- HTML, CSS, JavaScript, JSON and image files keep their browser `Content-Type`.
  `.md` and unrecognised extensions are served as `text/plain` with
  `X-Content-Type-Options: nosniff`.
- URLs are not rewritten. Relative URLs (`fetch("data.json")`, `src="app.js"`)
  work under the prefix. A root-absolute `/style.css` still points at the site
  root and does not resolve inside a mount.
- All mounts share one origin, so cookies and `localStorage` are shared across
  mockups.

Startup fails when no directory is given, when a path is not a directory, when a
base name starts with `.` (a **hidden entry**), or when two directories share a
base name. The serving line of the startup block shows the absolute directory
paths joined with `, `. `pane status` and `pane stop` work on the same `-addr`
port as any other pane.

[GLOSSARY.md](GLOSSARY.md) defines the vocabulary and [docs/adr/](docs/adr/) records
the boundary decisions.

## From another device

1. Confirm both devices are on the tailnet (`tailscale status`).
2. Start pane on the host and open the `url` line it prints. That URL uses the host's
   tailnet IP, so it needs no DNS.
3. The tailnet name works too: `http://coder.tail01a065.ts.net:8090/`.

If the browser says "This page isn't working", nothing is listening or the tailnet
cannot reach the port. Check on the host:

```sh
ss -ltn | grep 8090
tailscale status
```

A stopped pane is the usual cause, since it answers only while it runs. `pane status`
tells you whether it is.

## Check status

`pane status` prints the same block for a running server and exits 0. When no pane
answers it exits 1 and prints one line, which a script can test:

```sh
$ pane status
○ pane is not running at 127.0.0.1:8090
```

Pass the same `-addr` for a server started elsewhere:
`pane status -addr 127.0.0.1:8091`.

The check reads `/.pane-status` from the running server. That path is reserved and
hidden, so it cannot shadow a served file. It reports the served path, the public
URL, and the PID, and anything the tailnet ACL admits can read it.

A path whose name matches a subcommand (`status`, `stop`, `help`, or `mock`) is
served with a prefix or after a `--`: `pane ./status` or `pane -- status`.

## Stop it

`pane stop` sends the running server SIGTERM and waits for it to exit:

```sh
$ pane stop
● pane stopped
  pid      4242
```

It must run on the host serving pane, and `-addr` must name a local address, which
the default does. Use `-addr` for another loopback port:
`pane stop -addr 127.0.0.1:8091`. It exits 1 when no pane answers.

## Test

```sh
go test ./...
go vet ./...
```

The tests use `t.TempDir()` fixtures and loopback `httptest` servers, with no external
network.

Read-only, no authentication: the tailnet ACL is the boundary
([ADR-0001](docs/adr/0001-tailnet-is-the-auth-boundary.md),
[ADR-0002](docs/adr/0002-tailnet-port-over-serve-mount.md)). The optional path, file
or directory shape is [ADR-0003](docs/adr/0003-serve-one-file-or-directory.md), the
status path is [ADR-0004](docs/adr/0004-status-is-a-reserved-path.md), and serving
several folders on one port is
[ADR-0005](docs/adr/0005-one-port-with-name-prefixes.md).
