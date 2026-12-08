# The tailnet is pane's only auth boundary

pane serves an unauthenticated, read-only view of one directory tree. It binds a single
explicit address — the host's tailnet IP — and hides dot-prefixed entries. Authentication
is the tailnet itself: only devices the tailnet ACL admits can reach the port. We added no
app-level login, and the default bind is loopback so that running without flags exposes
nothing.

## Consequences

- Any device or user admitted to the tailnet can read every non-hidden file under the
  served root. Point `-dir` at trees you would be comfortable sharing with the tailnet.
- Hidden entries are a convenience against accidental exposure, not a secret store.
  `.env` under the served root is unreachable, but nothing encrypts the rest.
- If pane ever needs to leave the tailnet, real authentication comes first; the ACL is
  the control that has to be replaced, not supplemented.
