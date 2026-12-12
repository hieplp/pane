# The tailnet is pane's only auth boundary

_Status: accepted. The `-dir` and required-path clauses are superseded by ADR-0003._

pane serves an unauthenticated, read-only view of one directory tree. It binds every
interface on port 8090 (`0.0.0.0:8090`), so on a tailnet host it answers on the
tailnet address and on loopback; `-addr` narrows that. A **hidden entry** is never
served or listed under its own name, and an **escape** is answered exactly like a
missing file, through an fs adapter over the OS root handle. Authentication is the
tailnet itself: only the devices its ACL admits can reach the port. There is no
app-level login.

The all-interfaces default beats a loopback one because a loopback bind looks like it
works and is then unreachable from the other devices that are the point of the tool.
`-addr 127.0.0.1:8090` confines pane to the host, and `-addr` is the escape hatch in
general. Under the old `-dir` flag an invocation without a served root failed before
it listened; the path argument that replaced it defaults to the current directory
(ADR-0003).

## Consequences

- Any device or user admitted to the tailnet can read every file under the served
  root that is not a **hidden entry**. Point the path at a tree you would be
  comfortable sharing with the tailnet.
- Binding every interface also makes pane reachable from any other network the host
  is on, not just the tailnet. The ACL governs tailnet peers; anything else that can
  route to port 8090 gets the same unauthenticated view. No hardening was added for
  that.
- Hidden entries are a convenience against accidental exposure, not a secret store. A
  visible symlink that points at a hidden file still serves it, and nothing encrypts
  the rest of the tree.
- If pane ever needs to leave the tailnet, real authentication comes first. The ACL
  is the control that has to be replaced, not supplemented.
