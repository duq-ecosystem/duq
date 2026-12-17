# Design

Prerequisites: `release-versions` and `channel-setup` are merged; this change is archived after both. This design is
written against the code they leave: `DUQ_DEFAULT_CHANNEL` read by `cmd/duq`, the default channel handed to
`agent.New` as `Setup.Channel`, `begin` (called by `Start`), which keeps the address of the owner's account in the
default channel or fails with `the owner has no account in the default channel <name>`, and `greet`, called by the
runner when the sign-in loop signals `signedIn`.

`Start` runs before the inbox is opened: `runAgent` opens it once the bus is connected, and only then `Run` starts the
runner. So `greet` is not called from `Start`: `begin`, when the engine is signed in, puts the signal on `signedIn` (a
channel of capacity one that nothing else has filled before `Run`), and the runner greets on it, as after a sign-in.
No new mechanism: the signal of `channel-setup` is reused.

## Version and notes in the programs

`internal/version/version.go` gains:

```go
//go:embed VERSION
var file string //nolint:gochecknoglobals // go:embed fills only a package variable.

//go:embed notes
var notes embed.FS //nolint:gochecknoglobals // go:embed fills only a package variable.

// Version is the version of the source, the text of the file VERSION without its newline.
var Version = strings.TrimSuffix(file, "\n") //nolint:gochecknoglobals // Derived once from the embedded file.

// Note is what one version brought, told to a user.
type Note struct {
	Version string
	Text    string
}

// NotesSince returns the notes of every version after last up to Version, oldest first. With last empty, or with no
// version after last up to Version, it returns the note of Version alone.
func NotesSince(last string) ([]Note, error)
```

`NotesSince` reads every file of `notes`, takes the version from its name without `.md` and the text without its final
newline, and calls `since(all []Note, current, last string) ([]Note, error)`, a pure function that keeps the notes whose
version is greater than `last` and not greater than `current`, ordered by version, and returns the note of `current`
alone when `last` is empty or nothing is kept. Versions are compared part by part as integers, `major` first
(`strconv.Atoi` of each of the four parts). A file name that is not a version of four parts, or a missing note of
`Version`, is an error.

`Revision` is unchanged and keeps feeding `GET /health` and the node.

### The notes files

`internal/version/notes/<version>.md`, one per released version from `0.0.0.0` on. Rules, stated in
`CONTRIBUTING.md`:

- a few lines, each one thing the user can do now or notices, in the user's words: what the person who talks to Duq
  sees, not what changed in the code;
- English; the model retells them in the owner's language;
- written by the pull request that writes the version into `VERSION`, in the same pull request.

`internal/version/notes/0.0.0.0.md`:

```
- I talk with you in Telegram: write to me there in plain text and I answer.
- I keep our whole conversation and remember it after a restart.
- A long conversation goes on: I summarise its old parts myself.
- Only you, my owner, can talk to me; anyone else is told that I am private.
- You sign my engine in right here in the chat, and I delete your secret answers at once.
- When I come up on a new version, I tell you what it brought.
```

### The pipeline check

`internal/version/version_test.go` gains a test that reads `VERSION` and fails, naming the file, when
`notes/<version>.md` is missing or holds only white space, and when a file of `notes` is not named
`<major>.<minor>.<patch>.<fix>.md`. It runs in the step `Tests`, before anything is published. A table test of
`since` covers: last empty; last the previous version; last two versions back; last equal to current; last greater
than current; a version that has no note between last and current is simply absent.

### The release body

The step `Release` of the job `release` in `.github/workflows/ci.yaml` replaces `--generate-notes` with
`--notes-file "internal/version/notes/$version.md"`. The notes are not stored twice: the release shows the file of the
commit it is created on.

## The greeting of a version

`cmd/duq/core.go` passes `version.Version` and `version.NotesSince` to `agent.New`. `internal/agent` does not import
`internal/version` (A-3): it declares

```go
// Version is the version the core runs and the notes of the versions up to it.
type Version struct {
	Name  string
	Notes func(last string) ([]Note, error)
}

// Note is what one version brought, told to a user.
type Note struct {
	Version string
	Text    string
}
```

and the composition root adapts `version.NotesSince` into `Notes`. `agent.New` takes it after the limits:
`New(log, eng, j, in, ids, limits, ver, setup, channels...)`.

`state.apply` of an `input.received` whose origin starts with `version:` sets `state.lastVersion` to the rest of the
origin: the last version greeted is the latest such input in journal order.

`internal/agent/version.md`, embedded as `versionNote`, is the text of the input, with the version twice and the notes:

```
This is a notice from Duq's start, not a message of your owner: you have just come up on version %s. Greet your owner
in a few words, say that you now run version %s, and tell what your owner can do now that came with the versions
below. Speak to your owner as yourself, briefly, about what your owner can do, not about code. Write in the language
your owner writes to you in, or in English when your owner has not written yet.

%s
```

The notes are joined as `Version <version>:` on a line, the note's text below it, and one empty line between versions,
oldest first.

`greet` puts the input of the version in place of the fixed greeting:

1. `ver.Notes(state.lastVersion)`; an error is the error of the greeting.
2. `inbox.Put` of `Input{Origin: "version:" + ver.Name, Channel: setup.Channel.Name(), Address: <the address begin
   keeps>, User: <the owner's identifier, kept by Start>, Text: fmt.Sprintf(versionNote, ver.Name, ver.Name,
   <notes>)}`. An error of `Put` is the error of the greeting.

Each of these errors stops the core: `duq: <error>`.

The input takes the path of every input (A-7): the consumer appends its `input.received`, or, when the journal already
holds the origin `version:<version>`, acknowledges it and appends nothing (requirement `Everything that starts a turn
enters through the inbox` of `architecture`). That is the only mechanism that makes the greeting once per version; no
other state records a greeted version.

The turn is run, compacted, failed and delivered as any turn, in journal order after the inputs before it. The
note becomes the user message of the turn in the context, so later turns see that Duq came up on that version and what
it brought. A failed model call finishes the turn with its error, and `deliver` sends `Turn failed: <error>` to the
default channel. A send that fails stops the core, and the next start delivers it from the journal, as for any turn.

## Removed

- The constant `greeting`, the type `greetedData`, and the field `state.greeted`.
- `state.apply` keeps the case of the event type `owner.greeted`, which now returns nil: journals written by earlier
  versions hold it, and events are never changed (A-6). The comment above the constant says so.

## Version

`internal/version/VERSION` stays `0.0.0.0`: the first release holds everything done before the first installation,
this change included. The change adds `internal/version/notes/0.0.0.0.md` above.

## Documents

- `docs/capabilities.md`: the row of `version-greeting`, added with this change at order 9, moves to `in-progress`
  and then `done`.
- `CONTRIBUTING.md`: a pull request that writes a version writes its notes, by the rules above.
- `AGENTS.md`: the row of `internal/version` says the programs embed `VERSION` and the notes; the row of
  `internal/agent` names the greeting of a version in place of the greeting; the row of `.github/workflows/ci.yaml`
  is unchanged.
