# pane

Serve one directory tree or one file read-only over HTTP on your tailnet, so HTML
written inside code-server can be opened in a real browser on another device.

## Build and run

Install once, then serve the folder you are in:

```sh
go build -o ~/.local/bin/pane
cd ~/project/thing
pane
```

`pane` also takes a path: `pane ~/other/thing` serves another folder, and
`pane report.html` serves just that one file. With no path it serves the current
directory and prints its absolute path at startup, so check that line before sharing.

The default binds every interface (`0.0.0.0:8090`), so it answers on the host's tailnet
address and on loopback; `-addr` overrides that and may go before or after the path.
Startup prints the URL to open. Ctrl-C or SIGTERM shuts down within 5s.

- A **directory** is served as a tree: `/` serves its `index.html` when it exists,
  otherwise a **listing**.
- A **file** is served at `/` and under its own name, and is re-read on every request,
  so regenerating it needs no restart and no copy. Nothing else is exposed; a page that
  loads `style.css` or an image by relative path needs the directory instead.

Open the printed URL from another device on the tailnet.

## What a URL serves

- A **served file** answers `/` and its own name; every other path is `404`.
- `/` and `/sub/` serve that directory's `index.html` when it exists; otherwise pane
  generates a **listing**.
- `/sub/index.html` redirects to `/sub/`, so relative URLs resolve the same either way.
- HTML, CSS, JavaScript and common image types are served with their browser
  `Content-Type`.
- `.md` and extensions pane does not recognise are served as `text/plain`, so a file
  that happens to contain HTML cannot run as a page. Real `.html` files still render.
- `Range` requests get `206` with exactly the requested bytes, and `If-Modified-Since`
  is honoured, so seeking works and unchanged reloads are cheap.
- A **hidden entry** (a name starting with `.`) is never served or listed under its own
  name.
- An **escape** (a request path or symlink resolving outside the **served root**) is
  answered exactly like a missing file: `404`.

See [GLOSSARY.md](GLOSSARY.md) for the vocabulary and [docs/adr/](docs/adr/) for the
boundary decisions.

## From another device

1. Confirm both devices are on the tailnet (`tailscale status`).
2. Start pane on the host and read the URL it prints; it uses the host's tailnet IP, so
   it needs no DNS.
3. Open that URL on the other device, e.g. the MacBook. The tailnet name works too:
   `http://coder.tail01a065.ts.net:8090/`.

If the browser says "This page isn't working", either nothing is listening or the
tailnet cannot reach the port. Check on the host:

```sh
ss -ltn | grep 8090
tailscale status
```

A stopped process is the usual cause: pane only answers while it is running.

## Test

```sh
go test ./...
go vet ./...
```

The tests use only `t.TempDir()` fixtures and no network.

Read-only, no authentication: the tailnet ACL is the boundary
([ADR-0001](docs/adr/0001-tailnet-is-the-auth-boundary.md),
[ADR-0002](docs/adr/0002-tailnet-port-over-serve-mount.md)). The optional-path,
file-or-directory shape is [ADR-0003](docs/adr/0003-serve-one-file-or-directory.md).
