## Why

Duq answers `/connect` with `The owner sends: /key srv <key>`, and Telegram shows `The owner sends: /key srv`. The
channel takes Markdown, in which `<key>` is a tag; the texts of the commands and of a failed turn are not Markdown and
were given to it as if they were. The indents of `/connectors` were lost the same way, and a tool named `__init__`
would be shown bold.

## What Changes

- A text of Duq that no model wrote becomes Markdown in one place, where it is given to the channel, and is shown as
  it is written.

## Capabilities

### New Capabilities

### Modified Capabilities

- `formatted-answers`: the texts that are not Markdown

## Impact

`internal/channel` (`Plain`, with the rule of the marks the Telegram draft had), `internal/agent`. No table, variable,
process or dependency is added. An answer of the model is sent as before.
