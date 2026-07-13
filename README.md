# Hydro-Cli

## Introduction

hydro-cli is a command-line client for interacting with a HydroOJ server.

> This tool is developed using AI.

## Usage

hydro-cli [command]

Available Commands:
  
- completion  Generate the autocompletion script for the specified shell
- env         Re-run initial configuration
- help        Help about any command
- history     List submission history pages or show a record's details
- login       Authenticate against the HydroOJ server and save session cookies
- submit      Submit a solution file to a HydroOJ problem

Flags: -h, --help   help for hydro-cli

Use "hydro-cli [command] --help" for more information about a command.

---

## Development

First of all, you need to install [Go](https://go.dev/).

And just clone this repo and run `sh build.sh` to build the binary.

See [development.md](./development.md) for build, configuration, secrets
handling, and security details. Server URLs and other sensitive values are
supplied via environment variables (`.envd`), never hardcoded in source.