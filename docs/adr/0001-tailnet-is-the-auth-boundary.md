# The tailnet is pane's only auth boundary

_Status: accepted. The `-dir`/required-path clauses are superseded by ADR-0003._

pane serves an unauthenticated, read-only view of one directory tree. It binds every
interface on port 8090 (`0.0.0.0:8090`); on a tailnet host that means the tailnet address
and loopback, and `-addr` narrows it. A **hidden entry** is never served or listed under
its own name, and an **escape** is answered exactly like a missing file, through an fs
adapter over the OS root handle. Authentication is the tailnet itself: only devices the
tailnet ACL admits can reach the port. We added no app-level login. Running with no flags
exposes nothing at all: `-dir` is required, so an invocation without a **served root**
fails before it listens. When `-dir` is given the default binds all interfaces, chosen
over a loopback default because a loopback bind looks like it works and is then
unreachable from the other devices that are the whole point; `-addr 127.0.0.1:8090`
confines it to the host, and `-addr` is the escape hatch in general.

## Consequences

- Any device or user admitted to the tailnet can read every file under the served root
  that is not a **hidden entry**. Point `-dir` at trees you would be comfortable sharing
  with the tailnet.
- Binding every interface also makes pane reachable from any other network the host is on,
  not just the tailnet. The ACL still governs tailnet peers; anything else that can route
  to port 8090 gets the same unauthenticated view. No hardening was added for that.
- Hidden entries are a convenience against accidental exposure, not a secret store: a
  visible symlink that points at a hidden file still serves it, and nothing encrypts the
  rest of the tree.
- If pane ever needs to leave the tailnet, real authentication comes first; the ACL is
  the control that has to be replaced, not supplemented.
