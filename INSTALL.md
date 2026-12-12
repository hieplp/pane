# Install pane

pane is one Go binary; it creates no config files or data directory.

## Install

You need Go 1.27.3 or newer (`go version`; [downloads](https://go.dev/dl/)) and `~/.local/bin` on `PATH`. Then:

```sh
git clone https://github.com/hieplp/pane.git
cd pane
mkdir -p ~/.local/bin
go build -o ~/.local/bin/pane .
```

If `command -v pane` prints nothing, add the directory to your shell. For bash:

```sh
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.bashrc
source ~/.bashrc
```

For zsh, use `~/.zshrc`. Start a new shell after editing the file.

Check the result with `pane help`. The usage block must list `pane mock`; if it does not, the `pane` on `PATH` is older than the checkout, so rerun `go build -o ~/.local/bin/pane .` and confirm `command -v pane` names that file.

## Upgrade and uninstall

```sh
cd pane
git pull
go build -o ~/.local/bin/pane .
```

Run `pane stop` before replacing a binary that is serving; the new build takes effect on the next start. To remove it:

```sh
pane stop
rm ~/.local/bin/pane
```

Nothing else is created; deleting the clone removes the source.

## From another device

Both devices must be on the tailnet (`tailscale status`). Start pane on the host and open the printed `url` from the other device. The default binds `0.0.0.0:8090`, so the tailnet address and loopback both answer; `-addr` narrows the bind or changes the port. If the browser cannot connect, check `pane status` and that the port is listening (`ss -ltn | grep 8090`). Nothing listens until pane starts.

## Development

```sh
go test ./...
go vet ./...
```
