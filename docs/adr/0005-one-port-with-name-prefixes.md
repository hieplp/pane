# One port with name prefixes for several directories

`pane mock dir...` serves every named directory under one listening port, each at
`/<base-name>/`, where the base name is the name of the directory's absolute path and
mounts keep argument order. One port per folder was the alternative, but each port is
its own origin: cookies, `localStorage`, and any page that assumes one site would
behave differently from the mockup it is meant to reproduce. Prefixes keep one origin,
so several mockups are served the way they would ship. This extends ADR-0003's
one-path rule for the mockup case; every other command still takes at most one path.

`GET /` is a generated HTML page linking every mount as `/<name>/`; a request for
`/<name>` without the trailing slash is a `301` to `/<name>/`, so relative URLs resolve
the same either way. Inside a mount, serving is exactly directory mode. A base name
that starts with `.` is rejected, because no URL may name a **hidden entry**, and two
directories with the same base name are rejected, because one prefix cannot name both.
The alternative, disambiguating or numbering duplicates, hides an argument mistake
behind a URL nobody can predict.

URLs are not rewritten. Relative URLs (`fetch("data.json")`, `src="app.js"`) work
under the prefix, and a root-absolute `/style.css` points at the site root and does
not resolve inside a mount. That is the cost of one origin and no handler-side
rewriting: a mockup written for root-absolute URLs stays broken until its links are
made relative.

## Consequences

- All mounts share an origin, so cookies and `localStorage` set by one mockup are
  visible to the others. That is the point, and it also means one mockup can affect
  another through them.
- A root-absolute asset path silently resolves at the site root, usually as a `404`,
  rather than inside the mount. Relative paths are the requirement.
- The startup block keeps its shape; the serving line shows the absolute directory
  paths joined with `, `. The status report carries the same paths, and `pane status`
  and `pane stop` use the same `-addr` port as any other pane (ADR-0004).
- The generated index is the only content route without a mount prefix; `/.pane-status`
  stays reserved (ADR-0004). It is HTML built from the mount arguments, not a listing
  of the host filesystem.
- Hidden and duplicate base names fail before the server listens, so a running `mock`
  always has one unambiguous URL per directory.
