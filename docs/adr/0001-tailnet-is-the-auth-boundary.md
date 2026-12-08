# The tailnet is pane's only auth boundary

pane serves an unauthenticated, read-only view of one directory tree. It binds a single
explicit address — the host's tailnet IP — and hides dot-prefixed entries. Authentication
is the tailnet itself: only devices the tailnet ACL admits can reach the port. We added no
app-level login. Running with no flags exposes nothing at all: `-dir` is required, so an
invocation without a **served root** fails before it listens. When `-dir` is given the
default bind is the host's tailnet address, chosen over a loopback default because a
loopback bind looks like it works and is then unreachable from the other devices that are
the whole point; `-addr` is the escape hatch.

## Consequences

- Any device or user admitted to the tailnet can read every non-hidden file under the
  served root. Point `-dir` at trees you would be comfortable sharing with the tailnet.
- Hidden entries are a convenience against accidental exposure, not a secret store.
  `.env` under the served root is unreachable, but nothing encrypts the rest.
- If pane ever needs to leave the tailnet, real authentication comes first; the ACL is
  the control that has to be replaced, not supplemented.
