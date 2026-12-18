# 0015. Token from a password manager command (token_command)

Date: 2026-12-18

## Status

Accepted, amended by [0016](0016-token-command-no-terminal-and-rejected-token.md). Extends the token rule of [0001](0001-go-bubbletea-direct-rest.md)
("token from `JIRA_API_TOKEN` only").

## Context

The API token came from `JIRA_API_TOKEN` only, filled per run by a shell
wrapper such as `JIRA_API_TOKEN="$(pass-cli …)" jiraffe`. The password
manager takes about a second, and the terminal stays blank for that time,
because jiraffe cannot start before the wrapper hands over the token. Users
of other password managers (1Password, Bitwarden, keyrings) each need their
own wrapper.

The token must still never sit in a file, a log or an error message.

## Decision

- A new setting, `token_command`: a command, as one string, that prints the
  token. It is a command, not a secret, so it may live in the config file.
  `JIRA_API_TOKEN` wins when set.
- **Through the system shell**: `sh -c` on Unix (every system has it, unlike
  bash), `cmd.exe /d /s /c` on Windows (PowerShell starts too slowly; call it
  from the command when needed). The user writes the line as typed in that
  shell, quotes, pipes and variables included; the config file lives on one
  machine, so shell-specific syntax is fine. On Windows the line goes to
  cmd.exe as written (`SysProcAttr.CmdLine`), since cmd.exe does not parse
  Go's argument quoting. The string comes from the user's own config, never
  from Jira, so the shell adds no injection path. A generic command, not
  one integration per password manager: each has a command that prints a
  secret.
- **Fetched when needed, in the background**: the Jira client takes a token
  source (`jira.TokenSource`) and asks it on each request. `tokencmd.Cached`
  runs the command once per session and keeps the token in memory; callers
  that overlap share one run, a failure too. A failure is not kept: `R` on
  the failed board tries again, e.g. after unlocking the vault. jiraffe
  starts the run at launch, so the UI shows at once and the board loads when
  the token arrives.
- **No terminal input**: the command gets no stdin (Bubble Tea owns the
  terminal) and 30 seconds. Desktop-app unlock prompts work; a CLI that
  needs a typed password fails with a hint to unlock first.
- **Errors without secrets**: an error carries the exit status and the
  command's error output, sanitized and cut to 300 characters, never its
  standard output. A command the shell cannot find (exit 127, or 9009 from
  cmd.exe) gets no error output at all: when a token was pasted into
  `token_command`, the shell's "not found" message would repeat it.
- Output: the token is the trimmed output; empty or multi-line output is an
  error. Output and error output are capped at 64 KiB.

## Consequences

- No blank terminal on start; time to the first board is about the same,
  since the board still waits for the token. Caching the token on disk to
  skip the password manager stays out.
- One more way a misconfiguration shows: a failed command appears as a board
  load error rather than a message before start.
- The Windows path (cmd.exe quoting) is only checked by a Windows CI job;
  it cannot be run on the Linux development machine.
- A shell wrapper around `jiraffe` keeps working unchanged.
- Considered and rejected: the token itself in the config file (`api_token`,
  even limited to mode 0600). Config files end up in dotfiles repos, often
  public, and the unknown-key check that catches a pasted token would go.
