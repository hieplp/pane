# pane

A tiny HTTP file server that makes one directory tree, or one file, readable from any
device on the tailnet, so that HTML written inside code-server can be opened in a real
browser.

## Language

**pane**:
The service: a tailnet-reachable HTTP server that exposes one directory tree or one file
read-only.
_Avoid_: preview server, dev server, static site host

**served root**:
The single directory tree pane exposes when started on a directory, or with no path, the
current directory. Paths outside it do not exist to pane.
_Avoid_: docroot, web root, public dir

**served file**:
The single regular file pane exposes when started on a file. It is served at `/` and
under its own name; every other path is a missing file.
_Avoid_: single-file mode, page

**status**:
A running pane's report of the served path, public URL, and PID, read by `pane status`.
_Avoid_: health check, ping

**hidden entry**:
A file or directory whose name begins with `.`. Never served directly and never shown in
a listing.
_Avoid_: dotfile, secret file

**escape**:
A request path or symlink that resolves outside the served root. Answered exactly like a
missing file, so the root boundary cannot be probed.
_Avoid_: traversal, sandbox violation

**listing**:
The generated index pane returns for a directory that has no `index.html`.
_Avoid_: autoindex, directory browser
