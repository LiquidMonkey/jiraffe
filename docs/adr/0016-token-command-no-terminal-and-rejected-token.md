# 0016. token_command: no controlling terminal; a rejected token is fetched again

Date: 2026-12-18

## Status

Accepted. Amends [0015](0015-token-command.md).

## Context

Review of 0015 found three gaps:

- An empty stdin does not keep a command off the terminal. The child keeps
  jiraffe's controlling terminal, so `pass`, gpg's pinentry-curses and similar
  tools open `/dev/tty`, draw over the board and take its keys.
- `Cached` keeps a token for the whole session. When Jira rejects it (401),
  `R` sends the same token again, though the hint asks for a new one: a fixed
  vault item only counts after a restart.
- The shared run used the first caller's context. When that caller gave up,
  every waiter got its `context canceled` or deadline error.

## Decision

- **No controlling terminal** (Unix): the command starts in a new session
  (`Setsid`). A CLI that wants a typed password fails at once, as 0015
  expects; desktop unlock prompts still work. The session is its own process
  group, so a timeout kills the whole group, not only `sh`. Windows has no
  `/dev/tty` equivalent to guard; it stays as is.
- **A rejected token is dropped**: `jira.Client.OnRejected` hears of the token
  a 401 answered, and `tokencmd.Cached`'s `forget` drops it, so the next
  request (`R`) runs the command again. `forget` only drops the token it is
  given, so a late 401 for an old token keeps a newer one. With
  `JIRA_API_TOKEN` nothing changes: there is nothing to fetch again.
- **The run belongs to no caller**: `Cached` runs the command on
  `context.WithoutCancel` bounded by `Timeout`. Each caller, the first too,
  stops waiting when its own context ends; the run goes on for the others.

## Consequences

- A 401 for a wrong email also runs `token_command` again on the next `R`;
  one more password-manager call, no harm.
- A run nobody waits for any more still finishes (at most `Timeout`) and
  keeps its token for the next request.
- `tokencmd.Cached` returns two values; its one caller is `cmd/jiraffe`.
