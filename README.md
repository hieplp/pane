# pane

Serve one directory tree read-only over HTTP on your tailnet, so HTML written inside
code-server can be opened in a real browser on another device.

```sh
CGO_ENABLED=0 go build
./pane -dir ~/project/thing        # http://<tailnet-ip>:8090/
./pane -dir . -addr 127.0.0.1:8090 # this host only
```

`-dir` is required. The default binds every interface (`0.0.0.0:8090`), so it answers on
the tailnet address and on loopback; `-addr` overrides it. Ctrl-C or SIGTERM shuts down
within 5s.

Read-only, no authentication: the tailnet ACL is the boundary
([ADR-0001](docs/adr/0001-tailnet-is-the-auth-boundary.md),
[ADR-0002](docs/adr/0002-tailnet-port-over-serve-mount.md)).
