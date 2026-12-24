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
opj login --url openproject.example.com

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
| URL, in order of precedence | `--url`, `MANTIS_URL`, config file | `--url`, `OPENPROJECT_HOST`, config file |
| Token, in order of precedence | `MANTIS_TOKEN`, credential store | `OPENPROJECT_TOKEN`, config file, credential store |
| Config file, under your user config directory | `mantis-cli/config.json` | `opj/config.json` |

Where no credential store is available (a headless machine, CI, or SSH to a Mac
with a locked Keychain), use the environment variable. `opj login` also accepts
`--insecure-storage`, which keeps the token in a plain-text config file.

A token has all the permissions of your account.

## Common commands

Both tools name the same action the same way. A "ticket" below is a Mantis issue
(`mantis issue`) or an OpenProject work package (`opj wp`).

| Action | `mantis` | `opj` |
| --- | --- | --- |
| List (default: unfinished, assigned to you) | `mantis issue list` | `opj wp list` |
| Search anyone's, in any status | `mantis issue search <words>` | `opj wp search <words>` |
| Show one ticket | `mantis issue show <id>` | `opj wp show <id>` |
| Comment | `mantis issue comment <id> -m TEXT` | `opj wp comment <id> -m TEXT` |
| Create | `mantis issue create` | `opj wp create <subject>` |
| Change | `mantis issue update <id>` | `opj wp update <id>` |
| Download attachments | `mantis attach get <id>` | `opj attach get <id>` |
| Upload attachments | `mantis attach add <id> <file>...` | `opj attach add <id> <file>...` |

Shared flags:

- `-a, --assignee`: `me`, `any`, or a user (`mantis`: username or `none`; `opj`:
  user ID). `opj wp create` also accepts `none`, and `opj wp update` cannot
  change the assignee.
- `-s, --status`: `open`, `closed`, `all`, or a status name. In `mantis`,
  `closed` includes resolved issues.
- `-p, --project`: a project ID, a name, or an unambiguous part of a name.
- `--limit`: maximum results of `list` and `search`, 30 by default, 0 for all.
- `-m, --message` or `-F, --file` (`-` for stdin): comment text.
- `-d, --description` or `-F, --description-file`: description text.

`attach get` saves every attachment of the ticket, or only those given with
`--id`, as `<attachment-id>-<name>` in a per-ticket folder in the temp directory.
With `--dir` it saves there and needs `--overwrite` to replace a file.

## Only in `mantis`

| Command | What it does |
| --- | --- |
| `mantis project list` | Projects and their categories |
| `mantis issue list --filter F` | Server filter: `reported`, `monitored`, `unassigned`, or a saved filter ID |
| `mantis issue comment --private --attach` | Private comment, or one with files |

`--status`, `--search` and most `--assignee` values are applied on the client,
because the REST API does not offer them, so searching a large tracker takes
several requests.

## Only in `opj`

```sh
opj wp tree                          # your open work nested under parents
opj wp relate 123 456                # "relates"; -t for follows, blocks and others
opj check                            # reporting gaps: missing dates, overdue, stale
opj projects | types | statuses

opj time list                        # this week, with daily totals
opj time add 123 -H 1h30m -m "Code review" --activity Development
opj time edit 456 -H 2
opj time rm 456

opj attach rm 789
```

`wp create` and `wp update` fill an empty date when the status implies one, and
show it in the preview. `In progress` (`研發中`) sets the start date, and
`Closed` (`已完成`) sets the finish date. Existing dates are never overwritten,
and parents and milestones are left alone. `--start none` and `--due none` leave
the date empty, or clear it.

Both also take `--estimate` for the estimated work, such as `8`, `1h30m` or
`none`.

The preview of `wp update` names the assignee and says `NOT YOU` when the work
package belongs to someone else.

## Writing and scripting

Commands that change a tracker show a preview first. In a terminal they ask for
confirmation. Without one they send nothing unless `-y, --yes` is given.
`--json` prints JSON on stdout. Previews and errors go to stderr.

| Exit code | Meaning |
| --- | --- |
| 0 | success |
| 1 | error, including a change the server rejected |
| 3 | not confirmed, nothing was changed |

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
