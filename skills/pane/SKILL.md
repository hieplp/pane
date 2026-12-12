---
name: pane
description: Serve local files over HTTP with pane: one folder or file, or several mockup folders under /<name>/ on one port. Use to open or preview HTML, JSON, or JS in a browser, including from another device, or to check and stop the server.
---

# pane

pane prints the URL to open and serves files read-only until stopped. Run `pane help`; if `pane mock` is not in the usage block, install the current checkout with [`INSTALL.md`](../../INSTALL.md).

## Serve

```sh
pane ~/project/thing
pane ~/project/thing/report.html
pane
```

A directory serves its tree: `/` is `index.html`, or a listing without one. A file serves at `/` and its own name; siblings 404, so a page with relative CSS, JS, or JSON needs directory mode. No path serves the current directory.

For several mockup folders, mount each at `/<base-name>/` on one port and link them from `/`:

```sh
pane mock ~/mockups/login ~/mockups/checkout
pane mock ~/mockups/*/
```

Inside a mount, relative URLs work (`fetch("data.json")`, `src="app.js"`). Base names must be unique and must not start with `.`, and each argument must be a directory.

`-addr` goes before or after the paths. Default `0.0.0.0:8090`; use `-addr 127.0.0.1:8091` to stay local or avoid a used port. Keep it running while the page is needed, and give the user the `url` line from the startup block.

## Check and stop

```sh
pane status
pane stop
```

Both default to `127.0.0.1:8090`; pass the same `-addr` the server used. `status` exits 1 when nothing answers. `stop` runs on the host and signals the reported PID. Stop a server you started; leave the user's own server running.

## Rules

Hidden names and paths escaping the served root return 404, like a missing file. HTML, CSS, JS, JSON, and images keep their browser types; `.md` and unknown extensions are `text/plain` and never execute. Under `pane mock`, root-absolute URLs (`/style.css`) point at the site root, not the mount, and every mount shares one origin, so cookies and `localStorage` cross between them. Use relative URLs for mockups.

Verify a start: the process prints `pane is running` with `serving`, `url`, and `pid`; `pane status -addr <addr>` reports the same URL and PID; a request to the URL returns 200. From another device, check `tailscale status` and `ss -ltn | grep 8090`.
