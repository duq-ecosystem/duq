## ADDED Requirements

### Requirement: The provider is called through the maintained client of its protocol

The native adapter SHALL call the provider through `github.com/openai/openai-go/v4`, built with the transport and
the address of the adapter's configuration and with no retry. It SHALL declare no type of the provider's requests,
responses or stream of its own, except the fields the provider adds to the protocol.

#### Scenario: Pipeline: A failed request is sent once

- **WHEN** the provider answers a completion with the status 500
- **THEN** the adapter sent one request, and the step fails with the provider's message

#### Scenario: Pipeline: The provider's reasoning is reported and returned

- **WHEN** the provider streams `reasoning_content` and then content
- **THEN** the watcher is given the reasoning as it grows, and the reply holds it before the text

#### Scenario: Pipeline: The cached tokens are counted

- **WHEN** the provider's usage names cached prompt tokens
- **THEN** the reply's usage holds that count

#### Scenario: The owner is answered on the native engine

- **WHEN** the owner chooses the native engine by `/engine`, sends a message that needs a tool of a connected server,
  and approves its card
- **THEN** Duq writes the answer as it grows and answers with the tool's result
