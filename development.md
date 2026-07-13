# Hydro CLI — Development

This document describes how to build, run, and develop `hydro-cli`, a
command-line client for [HydroOJ](https://hydro.js.org/).

## Requirements

- [Go](https://go.dev/) **1.22.2** or newer.
- A reachable HydroOJ server and an account on it.

## Project layout

```
hydro-cli/
├── main.go              # CLI entrypoint (cobra root + commands)
├── build.sh             # Cross-platform release build script
├── internal/
│   ├── auth/            # Login + cookie persistence / jar
│   ├── config/          # Config file + .envd loading
│   ├── history/         # history subcommand (list / detail)
│   └── submit/          # submit flow + status polling
├── .envd.example        # Template for local secrets (committed)
└── .gitignore
```

State files (config, cookies, history) live under `~/.hydro-cli/`
(`$HOME/.hydro-cli` on Linux/macOS, `%USERPROFILE%\.hydro-cli` on Windows)
with restrictive permissions (`0700` dir, `0600` files).

## Configuration & secrets

The server URL and other sensitive values are **never** hardcoded in the
source. They are supplied through environment variables, optionally loaded
from a local dotenv file.

1. Copy the template and edit it:

   ```bash
   cp .envd.example .envd
   # then set HYDRO_CLI_BASE_URL to your real server URL
   ```

2. `.envd` is gitignored — do **not** commit it.

3. Supported variables:

   | Variable               | Purpose                                  | Default       |
   | ---------------------- | ---------------------------------------- | ------------- |
   | `HYDRO_CLI_BASE_URL`   | HydroOJ server base URL (setup default)  | _(none)_      |
   | `HYDRO_CLI_DEFAULT_LANG` | Default submission language           | `cc.cc17o2`   |

`hydro-cli` loads `.envd` (preferred) then `.env` on startup via a small
dependency-free parser in `internal/config`. Existing process environment
variables always take precedence.

> The first time you run any command, `hydro-cli` prompts you for the server
> URL and default language and writes them to `~/.hydro-cli/config.json`.
> If `HYDRO_CLI_BASE_URL` is set, it is offered as the default during setup.

## Build

From the repository root:

```bash
sh build.sh
```

This produces static binaries (CGO disabled) for
`windows/amd64`, `linux/amd64`, `darwin/amd64`, and `darwin/arm64` under
`dist/<timestamp>/<os>_<arch>/`.

For a local development build:

```bash
go build -o hydro-cli main.go
```

## Run (without building)

```bash
go run . env       # first-time setup (or reconfigure)
go run . login     # authenticate; password is prompted interactively
go run . submit    # submit a solution
go run . history   # list submission history
```

## Usage

```
hydro-cli [command]

Commands:
  env      Re-run initial configuration
  login    Authenticate against the HydroOJ server and save session cookies
  submit   Submit a solution file to a HydroOJ problem
  history  List submission history pages or show a record's details
```

Examples:

```bash
# Configure (prompts for server URL + language, or uses .envd defaults)
hydro-cli env

# Log in (password is always typed at the prompt — never passed as an arg)
hydro-cli login myuser

# Submit
hydro-cli submit <pid> /path/to/solution.cpp
hydro-cli submit <pid> /path/to/solution.cpp cc.cc17o2

# Inspect history
hydro-cli history          # page 1
hydro-cli history 2        # page 2
hydro-cli history <record-id>   # record details
```

## Security notes

- **No secrets in source.** The server URL is provided via `HYDRO_CLI_BASE_URL`
  / `.envd`, never committed.
- **Passwords are not CLI arguments.** `login` always reads the password from
  an interactive prompt to avoid leaking it through the shell history or the
  process list.
- **Local state is protected.** Config, session cookies, and history are stored
  under `~/.hydro-cli/` with `0700` / `0600` permissions.
- **Never commit** `.env`, `.envd`, or the `dist/` build output (see
  `.gitignore`).

## Testing / linting

```bash
go vet ./...
go build ./...
go test ./...
```
