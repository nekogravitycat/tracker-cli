# opj

A small command-line client for [OpenProject](https://www.openproject.org/) (API v3), built for
day-to-day work reporting by a person or an AI agent. It covers work packages, comments, time
entries and attachments. It is not a full client, and it is unrelated to the official
[openproject-cli](https://github.com/opf/openproject-cli).

## Install

Requires Go 1.26 or later. Works on Windows, macOS and Linux.

```sh
go install github.com/nekogravitycat/openproject-cli@latest   # installs "openproject-cli"
# or, from a checkout, to get the short name:
go build -o "$(go env GOPATH)/bin/opj" .                       # add .exe on Windows
```

## Log in

Create an API token in OpenProject under *Account settings > Access tokens*, then:

```sh
opj login --host openproject.example.com
opj whoami
```

The token is stored in the OS keychain (macOS Keychain, Windows Credential Manager, Secret
Service on Linux). If the keychain is unavailable, for example on a Mac reached over SSH, use
`--insecure-storage` to keep it in a plain-text file (mode `0600`) under your user config
directory. `OPENPROJECT_HOST` and `OPENPROJECT_TOKEN` override what is stored. A stored token is
only sent to the host it was saved for.

In terminals where the hidden prompt does not work (such as Git Bash's mintty), use PowerShell or
cmd, or pipe the token to `opj login --token-stdin`.

## Commands

```sh
# Look
opj wp list                          # open work packages assigned to you
opj wp list -s all -p Game           # any status, one project
opj wp tree                          # the same, nested under their parents
opj wp search load test              # anyone's, any status
opj wp show 123                      # details, comments, attachments
opj check                            # reporting gaps: missing dates, overdue, stale
opj projects | types | statuses

# Work packages
opj wp create "Write the report" --parent 100
opj wp update 123 -s "In progress"
opj wp update 123 -s Closed --due yesterday
opj wp update 123 -F notes.md        # replace the description
opj wp comment 123 -m "Deployed to staging"

# Time
opj time list                        # this week, with daily totals
opj time add 123 -H 1h30m -m "Code review" --activity Development
opj time edit 456 -H 2
opj time rm 456

# Attachments
opj attach add 123 report.pdf
opj attach get 789 -o report.pdf
opj attach rm 789
```

Run any command with `--help` for all of its flags.

## Writes and confirmation

Every command that changes something first prints what it is about to do and asks `y/N`. Without a
terminal it refuses and exits with code `3`; pass `--yes` to apply. Work package and time entry
changes are also validated by OpenProject before you are asked.

## Automatic dates

`wp create` and `wp update` fill an empty date when the status implies one, and show it in the
preview:

| New status | Filled with today |
| --- | --- |
| `In progress`, `研發中` | start date |
| `Closed`, `已完成` | finish date |

Existing dates are never overwritten. Parents and milestones are left alone. `--start` and `--due`
set a date explicitly.

## For scripts and agents

`--json` prints compact JSON on stdout. Previews and errors go to stderr.

| Exit code | Meaning |
| --- | --- |
| 0 | success |
| 1 | error, including a change rejected by OpenProject |
| 3 | not confirmed, nothing was changed |

A [Claude Code skill](skills/openproject/SKILL.md) is included. To install it, copy the
`skills/openproject` directory into `~/.claude/skills/`.

## Development

```sh
go test ./...
go vet ./...
```
