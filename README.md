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
Ctrl-C or SIGTERM shuts down within 5s. Startup prints the URL to open:

```sh
● pane is running
  serving  /home/you/project/thing
  url      http://100.79.39.117:8090/
  pid      4242
```

On a terminal the dot is green and the labels are dim; piped output stays plain
(`NO_COLOR` also disables the color).

- A **directory** is served as a tree: `/` serves its `index.html` when it exists,
  otherwise a **listing**.
- A **file** is served at `/` and under its own name, and is re-read on every request,
  so regenerating it needs no restart and no copy. Nothing else is exposed; a page that
  loads `style.css` or an image by relative path needs the directory instead.

Run `pane help` to list the commands. Open the printed URL from another device on the
tailnet.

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
2. Start pane on the host and open the `url` line it prints; it uses the host's tailnet
   IP, so it needs no DNS.
3. Open that URL on the other device, e.g. the MacBook. The tailnet name works too:
   `http://coder.tail01a065.ts.net:8090/`.

If the browser says "This page isn't working", either nothing is listening or the
tailnet cannot reach the port. Check on the host:

```sh
ss -ltn | grep 8090
tailscale status
```

A stopped process is the usual cause: pane only answers while it is running. `pane
status` checks whether it is.

## Check status

`pane status` prints the same block for a running server and exits 0. It exits 1 when no
pane answers and prints `○ pane is not running at 127.0.0.1:8090`, so scripts can test
it. For a server started on another address, pass the same `-addr`:
`pane status -addr 127.0.0.1:8091`.

The check reads `/.pane-status` from the running server. That path is reserved and hidden,
so it cannot shadow a served file; it reports the served path, public URL, and PID, and
anything the tailnet ACL admits can read it. To serve a folder or file whose name matches
a subcommand (`status`, `stop`, or `help`), prefix it: `pane ./status`.

## Stop it

`pane stop` sends the running server SIGTERM and waits for it to exit:

```sh
$ pane stop
● pane stopped
  pid      4242
```

It must run on the host serving pane, and `-addr` must name a local address (the default
does). Use `-addr` for another loopback port: `pane stop -addr 127.0.0.1:8091`. It exits 1
when no pane answers.

## Test

```sh
go test ./...
go vet ./...
```

The tests use `t.TempDir()` fixtures and loopback `httptest` servers; no external
network.

Read-only, no authentication: the tailnet ACL is the boundary
([ADR-0001](docs/adr/0001-tailnet-is-the-auth-boundary.md),
[ADR-0002](docs/adr/0002-tailnet-port-over-serve-mount.md)). The optional-path,
file-or-directory shape is [ADR-0003](docs/adr/0003-serve-one-file-or-directory.md), and
the status path is [ADR-0004](docs/adr/0004-status-is-a-reserved-path.md).
