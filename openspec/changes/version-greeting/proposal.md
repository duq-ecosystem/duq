# Proposal

## Why

The project owner wants Duq, when it comes up on a new version, to say so in the owner's default channel, with a
greeting that the model writes, naming the version. Duq has one channel today, Telegram, and will have many, so the
notion of a default channel is introduced now. The version is the one of `internal/version/VERSION` (change
`release-versions`).

## What Changes

- **Default channel.** Every user has a default channel: the channel Duq reaches the person through when it writes
  first. The first pairing of the owner makes the channel of that pairing the owner's default channel; a later pairing
  of the owner in another channel, or again in the same one, leaves it. The `identity` port's `User` carries it.
- **The programs know their version.** `internal/version` embeds the file `VERSION` and exposes its text as `Version`.
  `cmd/duq` hands it to the agent.
- **The greeting of a version.** At every start the core puts into the inbox an input of the owner whose origin is
  `version:<version>`, addressed to the owner's account in the owner's default channel, whose text tells the model
  that Duq has come up on that version and asks it to greet the owner and name the version. The input becomes a turn
  like any other: the model writes the greeting, and the answer is delivered to the default channel. The journal holds
  one `input.received` per origin, so the first start on a version greets the owner and every later start on the same
  version adds nothing and sends nothing.
- **The fixed greeting is replaced.** The greeting `Duq is installed and ready. Write to me here.`, sent once per
  channel and recorded as `owner.greeted`, is removed: the first start of a new installation is the first start on its
  version, so its greeting is the greeting of that version. The `owner.greeted` events of existing journals stay and
  are read and ignored.
- **A failed greeting is a failed turn.** A model call that fails finishes the turn with its error, and the owner
  receives `Turn failed: <error>` in the default channel, as for any turn; no fixed text replaces the greeting. The
  version counts as greeted: a restart on it sends nothing.
- **Version.** This change delivers a capability, so it writes `0.1.0.0` into `internal/version/VERSION`; its merge
  releases `0.1.0.0`, and the production server greets the owner when it comes up on it.

What is stored:

- the column `users.default_channel` (`text NOT NULL`): the name of the user's default channel. It lives on the user,
  not on an account, because pairing again replaces the account of a channel and the choice of the person must
  survive that. The migration fills it for existing users with the channel of their earliest account;
- the `input.received` of the greeting in the table `events`, with the origin `version:<version>`, and the events of
  its turn: the one place that says a version has been greeted. No table, column or variable records the last version.

Deliberately absent:

- a way to change the default channel, and a choice of it in the installer: with one channel there is nothing to
  choose; the change that adds a second channel adds the choice;
- a fixed greeting text, a template of the greeting, and any text sent when the model call fails other than the
  failed turn's own;
- a retry of a failed greeting, and a greeting on a later start of the same version;
- a greeting when an installation goes back to an older version that it has greeted before;
- a greeting of the node, and a greeting in a channel other than the default one;
- a version in `GET /health`, in the node's information reply, or in a log line;
- a comparison of versions: any version whose origin the journal does not hold is greeted.
