# Status is a reserved path on the served port

`pane status` finds a running server by requesting `/.pane-status` at the address it
would check (default `127.0.0.1:8090`) and reading a JSON report of the **served
root** or **served file**, the public URL, and the PID. The path is in the hidden
namespace, which is never a real entry, so it cannot shadow a file. The probe answers
only while the server is alive. A state file was the alternative, but it would need
cleanup and could report a crashed process as running.

## Consequences

- Anyone who can reach the port can read the served path and the PID. The tailnet ACL
  remains the only authentication boundary (ADR-0001).
- `status` is a subcommand, so a path literally named `status` is served with
  `pane ./status` or `pane -- status`.
- `pane stop` signals the reported PID, but only when the checked address is local, so
  a status report from another host cannot target a local process.
- A report with a missing or non-positive PID is rejected as "something else is
  listening, not pane" before any signal is sent. `pane stop` therefore never signals
  PID 0 or a negative PID, which the kernel reads as a process group.
- A server started before this endpoint existed answers the probe with `404`; restart
  it after upgrading.
