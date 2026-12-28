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

### Rules

- **`mise.toml` is the single source of truth.** If a check belongs in CI, it
  belongs as a task here. Don't add build logic to `.github/workflows/ci.yml`
  — it should only install mise and call `mise run ci`.
- **Tool versions are pinned in `mise.toml`** (`[tools]`), not in the
  workflow. `GOTOOLCHAIN=local` stops Go from fetching its own.
- **Adding a check:** add a task, then add it to `ci`'s `depends`. Local and
  CI pick it up automatically.