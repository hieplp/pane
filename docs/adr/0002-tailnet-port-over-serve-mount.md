# Reach pane on a plain tailnet port, not a Tailscale Serve mount

The root of `coder.tail01a065.ts.net` is already owned by the font proxy in front of
code-server (see the `code-server-webfont` setup). Adding pane there means
`tailscale serve --set-path`, which needs root on the host and edits the same serve
config that the proxy topology depends on. Instead, pane listens on a port on every
interface (`http://coder.tail01a065.ts.net:8090/`, or the tailnet IP directly): no sudo, no
TLS, no shared config.

## Consequences

- Traffic stays inside WireGuard, but the origin is plain HTTP, so browsers treat it as
  insecure and pages get no secure-context APIs (service workers, clipboard writes).
- Moving to `https://coder.tail01a065.ts.net/pane/` later is
  `tailscale serve --set-path /pane http://127.0.0.1:8090`, plus a handler change: the
  standard file server emits root-absolute URLs, which break under a path prefix unless
  the prefix is stripped and rewritten.
- The port is reachable by the whole tailnet, which is exactly why ADR-0001 is explicit
  about the ACL being the boundary.
