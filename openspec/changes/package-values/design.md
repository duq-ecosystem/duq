## Context

A header of a connector is a header of its server or a variable of its package. One is asked of the owner when it is
required and has no constant value; every other one without a constant value was dropped without a word.

## Decisions

**D-1. What a switch is.** The registry has no type for a switch. Two forms are certain: a named argument of the format
`boolean` that is required, and one whose name consists of the words `mcp` and `stdio` alone, which says the transport
Duq speaks. In the whole registry the second form matches seven arguments, each such a switch. An optional `boolean`
(`--verbose`) and any other argument without a value stay left out: they are a choice or lack a value.

**D-2. One rule of what is given.** A declared value that is constant is given, required or not; a value the owner gave
stands in place of it. The mark `Required` then says one thing, that the owner is asked.

**D-3. A value is named.** In `/key <name> <word> <rest>` the word is the name of a value when the server declares one of
exactly that name and something follows; otherwise the whole is the key of the first value waited for, as before.
The journal is given the name of the value and never the value.

**D-4. A given value takes effect at once.** The run of the command ends the sign-in under way and closes the held
session, since both were made without the value, and goes on with the connection.

**D-5. A failed connection is kept only when a value can mend it.** Publishers forget the mark of a required key, and
the server says so by failing. Without a kept connector there is nothing to give the value to.
