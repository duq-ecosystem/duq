# Proposal

## Why

The project owner wants Duq, when it comes up on a new version, to say so in the default channel, with a greeting that
the model writes, naming the version. The owner also wants the greeting to tell what came with the version: what Duq
can do now, briefly, in Duq's own manner, in words for the person who talks to Duq and not a developer's list of
changes. The model writes that text too, so it must be given the facts of each version. The version is the one of
`internal/version/VERSION` (change `release-versions`).

Prerequisites, archived before this change: `release-versions` (the version file and the job `release`, whose notes
this change replaces) and `channel-setup` (the default channel `DUQ_DEFAULT_CHANNEL`, written by the installer and read
by the core, and the sign-in of the engine in that channel, after which the greeting is sent).

## What Changes

- **The notes of a version.** At the owner's direct requirement, every released version has one file of notes,
  `internal/version/notes/<version>.md`: a few short lines, in English, that tell a user what the version brought, in
  the user's terms. It is the only place that states what a version brought. The programs embed the directory; the
  job `release` publishes the file of the version as the body of its GitHub release, in place of the notes GitHub
  generates from pull requests. A test fails the pipeline when the current version has no notes.
- **The programs know their version.** `internal/version` embeds `VERSION` and exposes its text as `Version`, and
  gives the notes of the versions after a given one, up to `Version`. `cmd/duq` hands both to the agent.
- **The greeting of a version.** When the core has started with its engine signed in, or when the sign-in of
  `channel-setup` succeeds, it puts into the inbox an input of the owner whose origin is `version:<version>`,
  addressed to the owner's account in the default channel of `DUQ_DEFAULT_CHANNEL`. Its text tells the model that Duq
  has come up on that version, gives the notes of every version after the last one greeted up to this one, and asks
  the model to greet the owner, name the version and tell what the owner can do now. The input becomes a turn like any
  other: the model writes the greeting, and the answer is delivered to the default channel. The journal holds one
  `input.received` per origin, so the first start on a version greets the owner and every later start on the same
  version adds nothing and sends nothing.
- **Versions jumped over.** The last version greeted is the version of the latest `input.received` with an origin
  `version:*` in the journal. A start on a version several releases later tells about each version after it, oldest
  first. A journal with no greeted version (a new installation, and the production installation at its first start on
  this change) gets the notes of the current version alone.
- **The fixed greeting is replaced.** The greeting `Duq is installed and ready. Write to me here.`, sent once per
  channel and recorded as `owner.greeted`, is removed: the first start of a new installation is the first start on its
  version, so its greeting is the greeting of that version. The `owner.greeted` events of existing journals stay and
  are read and ignored.
- **A failed greeting is a failed turn.** A model call that fails finishes the turn with its error, and the owner
  receives `Turn failed: <error>` in the default channel, as for any turn; no fixed text replaces the greeting. The
  version counts as greeted: a restart on it sends nothing.
- **Version.** The first release `0.0.0.0` holds everything done before the first installation, this change included,
  so `internal/version/VERSION` stays `0.0.0.0`. The change writes `internal/version/notes/0.0.0.0.md`, which tells
  what Duq can do in `0.0.0.0`; the release `0.0.0.0` shows it, and the owner hears it in the greeting after the
  sign-in of the first installation.

What is stored:

- the files `internal/version/notes/<version>.md` in the repository, one per released version from `0.0.0.0` on: the
  one place of what a version brought. The GitHub release of a version shows the same file, published from it by the
  pipeline; it is not written by hand;
- the `input.received` of the greeting in the table `events`, with the origin `version:<version>`, and the events of
  its turn: the one place that says a version has been greeted, and the source of the last version greeted. No table,
  column or variable records a version.

Deliberately absent:

- a default channel of a user, a column of it and a migration: the default channel is the installation's
  `DUQ_DEFAULT_CHANNEL` of `channel-setup`;
- a fixed greeting text, a template of the greeting, and any text sent when the model call fails other than the
  failed turn's own;
- a developer changelog, which `release-versions` lists as absent: the notes of a version are the owner's direct
  requirement, what the person who talks to Duq can do now, told to that person; notes written for developers and
  notes generated from commits or pull requests are absent;
- a check of what the notes say, or of their length, beyond that the file of the current version exists and is not
  empty;
- a retry of a failed greeting, and a greeting on a later start of the same version;
- a greeting when an installation goes back to an older version that it has greeted before; an installation that goes
  back to an older version it has not greeted gets the notes of that version alone;
- a greeting of the node, and a greeting in a channel other than the default one;
- a version or notes in `GET /health`, in the node's information reply, or in a log line.
