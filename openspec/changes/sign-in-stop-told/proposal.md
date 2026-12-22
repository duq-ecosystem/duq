## Why

A restart of the core ends a sign-in under way and nobody is told. On production a sign-in link given at 07:46 died
with the deployment of 07:52: no notice followed, and asked for the link again Duq repeated the dead link from the
conversation. Every other end of a sign-in whose link was given — the connection, a refusal, a link nobody used in
time, Duq's own failure — is given to the core as a notice (`The end of a sign-in reaches Duq as an input`); the end
by the core's stop alone was left out (`connector-outcome`: "A sign-in ended by … the core's stop gives no notice").
The fact that the link is no longer good then lives nowhere: the sign-in was in memory only
(`What connector-sign-in stores`), and the conversation, the one place that outlives the restart, still holds the
link as good.

## What Changes

- A sign-in whose link was given and which the core's stop ends is given to the core as a notice, as every other end
  of such a sign-in is: `"<title>" was not signed in to: Duq stopped before the sign-in was finished, and its link is
  no longer good.` The notice is an input of the journal, so the model answers it after the start
  (`The journal is the queue of inputs`).
- A sign-in that ended well is told as the connection also when the core stopped while it ended: the check of the
  stop no longer hides an end that happened.
- The description of `connectors_connect` tells the model that a sign-in link is never repeated from the
  conversation: connecting the server again gives the link that is good now — the same link while its sign-in is
  under way (`A second request gets the same link`), a new one otherwise.

Unchanged: a sign-in under way is kept in memory only, and a restart ends it. A sign-in ended by the removal of its
connector, or stopped before its link, gives no notice. `/connectors` shows a connector that is kept and not
connected with `waits for a sign-in`, as after a link nobody used in time: the connector waits for the owner's
sign-in, whether or not a link is good at that moment.

## Capabilities

### Modified Capabilities

- `connector-sign-in`: the end of a sign-in by the core's stop is told.

## Impact

Code: `internal/connectors/manager` (`signin.go`: the end of a sign-in; `provider.go`: the description of
`connectors_connect`). Stored: nothing new; no table, no migration, no secret; the notice is an `input.received` of
the journal, as every notice. Dependencies: none.

Deliberately absent:

- No sign-in under way is stored, and none is taken up again after a start.
- Nothing is read at the start to find the sign-ins a stop ended: the row of a connector does not say whether a link
  was given, and a row kept by a link nobody used in time, already told, would be told again at every start.
- A core that is killed, or whose machine fails, tells nothing: it has no moment to write the notice in. The link is
  then dead and still named in the conversation; asking Duq for the link again gives a new one.
