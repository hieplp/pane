# pane

Serve one directory tree read-only over HTTP on your tailnet, so HTML written inside
code-server can be opened in a real browser on another device.

## Build and run

```sh
CGO_ENABLED=0 go build
./pane -dir ~/project/thing        # prints http://<host>:8090/
./pane -dir . -addr 127.0.0.1:8090 # this host only
```

`-dir` is required and must be an existing directory. The default binds every interface
(`0.0.0.0:8090`), so it answers on the host's tailnet address and on loopback; `-addr`
overrides that. Startup prints the URL to open. Ctrl-C or SIGTERM shuts down within 5s.

Open the printed URL from another device on the tailnet, for example
`http://coder.tail01a065.ts.net:8090/` or `http://100.79.39.117:8090/`.

## What a URL serves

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

## View one generated file

Point `-dir` at the directory that contains it:

```sh
./pane -dir /tmp
```

then open `http://<host>:8090/report.html`. Everything under `/tmp` that is not a hidden
entry becomes readable by the tailnet, so prefer a dedicated directory:

```sh
mkdir -p ~/pane-view
cp ~/report.html ~/pane-view/
./pane -dir ~/pane-view
```

A page that references stylesheets, scripts or images by relative path needs those files
beside it, so copy the whole directory rather than a single file. If the report is
regenerated, copy it again; a hard link (`ln`, same filesystem only) keeps serving the
same inode and does not follow a replacement at the original path.

## From another device

1. Confirm both devices are on the tailnet (`tailscale status`).
2. Start pane on the host and read the URL it prints.
3. Open that URL on the other device, e.g. the MacBook:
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
[ADR-0002](docs/adr/0002-tailnet-port-over-serve-mount.md)).
