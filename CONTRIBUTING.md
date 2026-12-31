# Contributing

## Development checks: mise

All build/lint/test checks are defined as [mise](https://mise.jdx.dev) tasks
in [`mise.toml`](mise.toml). The GitHub Actions workflow is a thin wrapper
that runs the exact same command developers run locally — there is no second
list of checks to keep in sync.

### Setup

Install mise (nix, `brew install mise`, or `curl https://mise.run | sh`),
then from the repo root:

```sh
mise install   # installs the pinned Go toolchain from mise.toml
mise trust     # one-time: approve this repo's config
direnv allow   # one-time: approve the .envrc (see below)
```

The repo ships a [direnv](https://direnv.net) `.envrc` that sets
`MISE_OVERRIDE_TOOL_VERSIONS_FILENAMES=none`. mise otherwise reads your
`~/.tool-versions` (asdf's config) and warns about entries it can't resolve
(e.g. `tenv`). This repo's toolchain is managed by asdf; mise only needs the
pins in `mise.toml`, so the `.envrc` tells it to skip `.tool-versions`. If you
don't use direnv, either `export` that variable yourself or ignore the warning
(it's cosmetic — the checks still run).

### Running checks

```sh
mise run ci        # everything CI runs — use this before pushing
```

Individual tasks:

| Task           | What it does                  |
|----------------|-------------------------------|
| `mise run fmt` | fails if any file isn't gofmt-clean |
| `mise run lint`| `go vet ./...`                |
| `mise run test`| `go test -race ./...`         |
| `mise run build`| `go build ./...`             |
| `mise run flake`| verifies the Nix flake builds (skipped if nix isn't installed) |
| `mise run install` | builds from this checkout and installs to `~/.local/bin` |

### Nix flake

The repo ships a `flake.nix` that builds the systray app with Nix
(`buildGoModule`, with CGO enabled for the Cocoa systray backend):

```sh
nix build      # builds ./result/bin/tubes
nix run        # builds and runs it
nix develop    # dev shell with Go + golangci-lint
```

`mise run flake` (part of `mise run ci`) verifies the flake builds. The CI
workflow installs nix (DeterminateSystems/nix-installer-action) so the check
really runs there; the task still skips gracefully when nix isn't installed,
e.g. on machines without it.

The flake also exports a home-manager module (`homeManagerModules.default`,
source in `nix/home-manager.nix`): `programs.tubes.enable` installs the
binary, writes `~/.config/tubes.yaml` from `programs.tubes.settings`, and
runs tubes as a launchd agent (darwin only).

**When Go dependencies change**, update `vendorHash` in `flake.nix`: run
`nix build` and paste in the hash it reports in the mismatch error.

### Rules

- **`mise.toml` is the single source of truth.** If a check belongs in CI, it
  belongs as a task here. Don't add build logic to `.github/workflows/ci.yml`
  — it should only install the toolchains (mise, nix) and call `mise run ci`.
- **Tool versions are pinned in `mise.toml`** (`[tools]`), not in the
  workflow. `GOTOOLCHAIN=local` stops Go from fetching its own.
- **Adding a check:** add a task, then add it to `ci`'s `depends`. Local and
  CI pick it up automatically.