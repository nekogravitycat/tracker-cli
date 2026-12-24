# tracker-cli

Command-line clients for the company's trackers, built to be used by both people
and coding agents. They run on Windows, macOS and Linux.

| Command | Server | For |
| --- | --- | --- |
| `mantis` | [MantisBT](https://www.mantisbt.org/) REST API | reading and updating bugs |
| `opj` | [OpenProject](https://www.openproject.org/) API v3 | reporting work: work packages, comments, time, attachments |

## Install

Requires Go 1.26 or later. From a checkout:

```bash
go install ./cmd/mantis ./cmd/opj
```

This puts both commands in `$(go env GOPATH)/bin`, which must be on your `PATH`.

## Log in

```bash
# Create the token under My Account > API Tokens.
mantis login --url https://mantis.example.com
# Create the token under Account settings > Access tokens.
opj login --host openproject.example.com

mantis whoami
opj whoami
```

The token is typed hidden, verified against the server, and stored in the system
credential store (Windows Credential Manager, macOS Keychain, or the Secret
Service on Linux). A stored token is only sent to the server it was saved for.
`--token-stdin` reads the token from standard input, for terminals where the
hidden prompt does not work (such as Git Bash's mintty).

| | `mantis` | `opj` |
| --- | --- | --- |
| URL, in order of precedence | `--url`, `MANTIS_URL`, config file | `OPENPROJECT_HOST`, config file |
| Token, in order of precedence | `MANTIS_TOKEN`, credential store | `OPENPROJECT_TOKEN`, config file, credential store |
| Config file, under your user config directory | `mantis-cli/config.json` | `opj/config.json` |

Where no credential store is available (a headless machine, CI, or SSH to a Mac
with a locked Keychain), use the environment variable. `opj login` also accepts
`--insecure-storage`, which keeps the token in a plain-text config file.

A token has all the permissions of your account.

## `mantis` commands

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

`--status` and `--search` are applied on the client, because the REST API does
not offer them, so searching a large tracker takes several requests.

## `opj` commands

```sh
opj wp list                          # open work packages assigned to you
opj wp list -s all -p Game           # any status, one project
opj wp tree                          # the same, nested under their parents
opj wp search load test              # anyone's, any status
opj wp show 123                      # details, comments, attachments
opj check                            # reporting gaps: missing dates, overdue, stale
opj projects | types | statuses

opj wp create "Write the report" --parent 100
opj wp update 123 -s "In progress"
opj wp update 123 -s Closed --due yesterday
opj wp update 123 -F notes.md        # replace the description
opj wp comment 123 -m "Deployed to staging"

opj time list                        # this week, with daily totals
opj time add 123 -H 1h30m -m "Code review" --activity Development
opj time edit 456 -H 2
opj time rm 456

opj attach add 123 report.pdf
opj attach get 789                   # saved as 789-<name>
opj attach rm 789
```

`wp create` and `wp update` fill an empty date when the status implies one, and
show it in the preview. `In progress` (`研發中`) sets the start date, and
`Closed` (`已完成`) sets the finish date. Existing dates are never overwritten,
and parents and milestones are left alone.

## Writing and scripting

Commands that change a tracker show a preview first. In a terminal they ask for
confirmation. Without one they send nothing unless `--yes` is given. `--json`
prints JSON on stdout.

| Exit code | `mantis` | `opj` |
| --- | --- | --- |
| Success | 0 | 0 |
| Error | 1 | 1 |
| Not confirmed, nothing sent | 2 | 3 |

API calls never follow redirects, so set the URL to the address the server
really uses.

## Use from Claude Code

Copy the skills so that they are available in every project:

```bash
# macOS / Linux / Git Bash
mkdir -p ~/.claude/skills && cp -r skills/mantis skills/openproject ~/.claude/skills/
```

```powershell
# Windows PowerShell
New-Item -ItemType Directory -Force ~/.claude/skills | Out-Null
Copy-Item -Recurse -Force skills/mantis, skills/openproject ~/.claude/skills/
```

## Compatibility

`mantis` is written against MantisBT 2.28.4. The token is sent in the
`Authorization` header without a `Bearer` prefix, which versions before 2.29
require and later versions still accept as deprecated. If every request returns
401 with a valid token, the web server may be stripping the header.

## Development

```bash
go test ./...
go vet ./...
```

| Path | Contents |
| --- | --- |
| `cmd/` | entry point of each command |
| `internal/kit/` | shared: confirmation, output cleaning, credentials, URLs, HTTP policy, file names |
| `internal/mantis/`, `internal/openproject/` | API client, config and commands of each tracker |
| `skills/` | Claude Code skills |

Tests run against a fake server and need no credentials.
