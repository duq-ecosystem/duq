# Design

## Version in the programs

`internal/version/version.go` gains:

```go
//go:embed VERSION
var file string //nolint:gochecknoglobals // go:embed fills only a package variable.

// Version is the version of the source, the text of the file VERSION without its newline.
var Version = strings.TrimSuffix(file, "\n") //nolint:gochecknoglobals // Derived once from the embedded file.
```

The test of `release-versions` already fixes the form of the file. A test of this change states that `Version` is the
file's text without its final newline. `Revision` is unchanged and keeps feeding `GET /health` and the node.

`cmd/duq/core.go` passes `version.Version` to `agent.New`; `internal/agent` does not import `internal/version` (A-3).

## Default channel

Migration `internal/migrations/0005_default_channel.sql`:

```sql
-- +goose Up
ALTER TABLE users ADD COLUMN default_channel text;
UPDATE users u SET default_channel = (
    SELECT a.channel FROM channel_accounts a WHERE a.user_id = u.id ORDER BY a.created_at, a.channel LIMIT 1);
ALTER TABLE users ALTER COLUMN default_channel SET NOT NULL;
```

A user without an account leaves the column empty, and `SET NOT NULL` fails the migration and the start: there is no
such user, because `PairOwner` creates a user with its account in one transaction.

`identity.User` gains `DefaultChannel string`: the name of the channel Duq reaches the person through when it writes
first. `internal/identity/postgres`:

- `Resolve` and `Owner` select `u.default_channel` into it;
- `PairOwner` creates a missing owner with `INSERT INTO users (owner, default_channel) VALUES (true, $1)`, `$1` the
  channel of the account; an existing owner's row is not changed.

The port keeps its three methods (A-4).

## The greeting of a version

`agent.New` takes the version after the limits: `New(log, eng, j, in, ids, limits, version, channels...)`.

`internal/agent/version.md`, embedded as `versionNote`, is the text of the input, with one `%s` for the version:

```
This is a notice from Duq's start, not a message of your owner: you have just come up on version %s. Greet your owner
in a few words and say that you now run version %s. Write in the language your owner writes to you in, or in English
when your owner has not written yet.
```

It is formatted with `fmt.Sprintf(versionNote, version, version)`.

`Start` keeps its order up to the failing of interrupted turns, and then, in place of the fixed greeting, puts the
input of the version:

1. Of the owner's accounts, the one whose channel is `owner.DefaultChannel`; none is the error
   `the owner has no account in the default channel <name>`.
2. That channel must be one the core runs; otherwise the error `the default channel <name> is not run by the core`.
3. `inbox.Put` of `Input{Origin: "version:" + version, Channel: <name>, Address: <account address>, User: owner.ID,
   Text: <note>}`. An error of `Put` is the error of `Start`.

Each of these errors stops the start: `duq: <error>`.

The input takes the path of every input (A-7): the consumer appends its `input.received`, or, when the journal already
holds the origin `version:<version>`, acknowledges it and appends nothing (requirement `Everything that starts a turn
enters through the inbox` of `architecture`). That is the only mechanism that makes the greeting once per version; no
other state records a greeted version.

The turn is run, compacted, failed and delivered as any turn, in journal order after the inputs before it. The
note becomes the user message of the turn in the context, so later turns see that Duq came up on that version. A
failed model call finishes the turn with its error, and `deliver` sends `Turn failed: <error>` to the default channel.
A send that fails stops the core, and the next start delivers it from the journal, as for any turn.

## Removed

- The constant `greeting`, the method `greet`, the type `greetedData`, and the field `state.greeted`.
- `state.apply` keeps the case of the event type `owner.greeted`, which now returns nil: journals written by earlier
  versions hold it, and events are never changed (A-6). The comment above the constant says so.

## Version

`internal/version/VERSION` becomes `0.1.0.0`.

## Documents

- `docs/capabilities.md`: the row of `version-greeting`, added with this change at order 9, moves to `in-progress`
  and then `done`.
- `AGENTS.md`: the row of `internal/version` says the programs embed `VERSION`; the row of `internal/identity` names
  the default channel; the row of `internal/agent` names the greeting of a version in place of the greeting.
