# One optional path: a file, a directory, or the current directory

_Status: accepted. The at-most-one-path clause is extended by ADR-0005 for `pane mock`._

pane takes at most one path. A directory becomes the **served root**; a file becomes
the **served file**, answered at `/` and under its own name and reopened per request.
With no path, the current directory is the served root and startup prints its absolute
path. This replaces the required `-dir` flag from ADR-0001. Serving one file is the
narrowest exposure for one generated page, and defaulting to the current directory
makes `cd project && pane` one command. A named path still narrows what is served, and
hidden entries are still filtered, so the tailnet ACL remains the only authentication
boundary (ADR-0001).

## Consequences

- With no path, every non-hidden entry under the current directory is readable on the
  tailnet. Run pane in the project directory you mean to share, or name a narrower
  path.
- A page that loads relative assets needs directory mode. File mode answers siblings
  with `404`, which shows up as missing styles or images.
- A hidden file name is rejected at startup, so the hidden-entry rule stays true for
  the **served file**.
- A hidden directory name is accepted as the **served root**. The root's own name
  never appears in a URL, so no URL names a hidden entry, and the directory's
  non-hidden children are served like any other tree.
