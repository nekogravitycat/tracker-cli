# mantis-cli

A command-line client for the [MantisBT](https://www.mantisbt.org/) REST API,
built to be used by both people and coding agents. It runs on Windows, macOS and
Linux.

## Install

Requires Go 1.26 or later.

```bash
go install ./cmd/mantis
```

This puts `mantis` in `$(go env GOPATH)/bin`, which must be on your `PATH`.

## Log in

Create a token in Mantis under **My Account > API Tokens**, then:

```bash
mantis login --url https://mantis.example.com
mantis whoami
```

The token is typed hidden, verified against the server, and stored in the
system credential store (Windows Credential Manager, macOS Keychain, or the
Secret Service on Linux). The URL is stored in `mantis-cli/config.json` under
your user config directory.

| Setting | Order of precedence |
| --- | --- |
| URL | `--url`, `MANTIS_URL`, config file |
| Token | `MANTIS_TOKEN`, credential store |

The stored token is tied to the URL it was saved for.

Use `MANTIS_TOKEN` where no credential store is available, for example on a
headless machine, in CI, or over SSH on macOS when the Keychain is locked.
`mantis logout` removes the stored token; revoke it in Mantis to disable it.

## Commands

| Command | What it does |
| --- | --- |
| `mantis whoami` | Current account, access level and server version |
| `mantis project list` | Projects and their categories |
| `mantis issue list` | List or search issues (`--filter`, `--project`, `--status`, `--unresolved`, `--search`, `--limit`) |
| `mantis issue get <id>` | One issue with notes and attachment list |
| `mantis issue download <id>` | Save attachments, including those on notes |
| `mantis issue note add <id>` | Add a note (`--text` or `--file`, `--private`, `--attach`) |
| `mantis issue update <id>` | Change `--status`, `--resolution`, `--assign`, `--priority`, `--severity` |
| `mantis issue create` | Report an issue |
| `mantis issue attach <id> <file>...` | Upload files |

Add `--json` for machine-readable output. `--status` and `--search` are applied
on the client, because the REST API does not offer them, so searching a large
tracker takes several requests.

## Writing safely

Commands that change Mantis show a preview first. In a terminal they ask for
confirmation. Without one they send nothing unless `--yes` is given.

Exit codes: `0` success, `1` error, `2` not confirmed, nothing sent.

A token has all the permissions of your account. Mantis has no read-only tokens.

## Use from Claude Code

Copy the skill so that it is available in every project:

```bash
# macOS / Linux / Git Bash
mkdir -p ~/.claude/skills && cp -r skills/mantis ~/.claude/skills/
```

```powershell
# Windows PowerShell
New-Item -ItemType Directory -Force ~/.claude/skills | Out-Null
Copy-Item -Recurse -Force skills/mantis ~/.claude/skills/
```

## Compatibility

Written against MantisBT 2.28.4. The token is sent in the `Authorization` header
without a `Bearer` prefix, which versions before 2.29 require and later versions
still accept as deprecated. If every request returns 401 with a valid token, the
web server may be stripping the header.

## Development

```bash
go test ./...
```

Tests run against a fake server and need no credentials.
