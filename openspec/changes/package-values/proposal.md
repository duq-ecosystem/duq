## Why

Two kinds of servers of the registry cannot be used though Duq runs their packages. Eight declare the switch that
starts their MCP server, `--mcp`, `--mcp-stdio` or `--start`, as an argument without a value, which Duq leaves out:
the program prints its usage and ends. And 291 of the 1564 package servers, with 3584 servers that have an address,
declare a key they do not mark as required: Duq asks for none, and the owner has no way to give it.

## What Changes

- A switch that starts the server is given to the package.
- `/key <name> <value> <key>` gives a server any value it declares, by its name, before or after it is connected.
- The text of a connection and the list name the values a server takes without requiring them.
- A server that takes such a value and fails to connect stays kept, so that the value can be given.

## Capabilities

### New Capabilities

### Modified Capabilities

- `local-connectors`: the arguments and the variables a package is given
- `external-connectors`: a value given by its name, and what is kept and told of it

## Impact

`internal/connectors/manager`, `internal/connectors/registry`, `internal/connectors`. No table, variable, process or
dependency is added. A value is kept where a key is, in the secret `connector/<identity>`.

Deliberately absent: a way to give an argument its value, and the descriptions of the values a server takes, of which
one server declares some sixty.
