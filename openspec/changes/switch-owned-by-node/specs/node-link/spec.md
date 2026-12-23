## ADDED Requirements

### Requirement: A switch lives as long as the node

A node SHALL run a switch it is asked for in the context of its own run: the end of the request, of the tunnel or
of the core SHALL NOT end the switch, and the node's stop SHALL. The node SHALL answer the request with the outcome
of the switch, and SHALL log that outcome when the switch returns: `engine switched`, or `engine not switched` with
`error`, each with `request_id` and `engine`.

#### Scenario: A switch from the chat is ended in the node's log
- **GIVEN** the production installation on `antigravity`, with `claude` signed in before
- **WHEN** the owner presses `claude` under the answer to `/engine`, and after `Engine: claude` the journal of the
  unit of the node is read on the server
- **THEN** it holds, after the line `engine switch request` of that press, a JSON line with `msg` equal to
  `engine switched` and `engine` equal to `claude`

#### Scenario: Pipeline: A switch goes on when its tunnel ends
- **GIVEN** the node's application `alpha` joined in one process to a core, and a switch that waits
- **WHEN** the switch of `alpha` to `two` is asked with the request identifier `0123`, and the core ends
- **THEN** the request fails, the node logs `disconnected`, and the context of the switch has not ended
- **AND** when the switch returns, the node logs a JSON line with `msg` equal to `engine switched`, `request_id`
  equal to `0123` and `engine` equal to `two`

#### Scenario: Pipeline: A node that stops ends its switch
- **GIVEN** the node's application `alpha` connected to the link, and a switch that returns when its context ends
- **WHEN** the switch of `alpha` is asked, and the node is stopped
- **THEN** the context of the switch ends as canceled, and the request fails

#### Scenario: Pipeline: A switch that fails is logged by the node
- **GIVEN** the node's application `alpha` connected to the link, whose switch fails with `boom`
- **WHEN** the switch of `alpha` to `two` is asked with the request identifier `0123`
- **THEN** the node logs a JSON line with `msg` equal to `engine not switched`, `request_id` equal to `0123`,
  `engine` equal to `two` and `error` equal to `boom`

## MODIFIED Requirements

### Requirement: The node's application is given two functions of the machine
`node.Run` SHALL take `node.Node`, the node's `nodes.Name`, the revision, the log and two functions `cmd/duq-node`
gives of `internal/node/host`, the switch of the engine and the readiness, for which `internal/node` SHALL declare no
interface; and the `nodes.Key`, returning `ErrRefused` for a refused one. `Run` SHALL build the service itself, with
its context and the stop of it; the service SHALL not be exported. A failed readiness SHALL end the node with
`readiness notification: <error>`.

#### Scenario: Pipeline: A node whose readiness fails ends with its error
- **GIVEN** the node's application with a readiness that fails with `no socket`
- **WHEN** the core accepts the node's tunnel
- **THEN** `Run` returns an error whose text is `readiness notification: no socket`, and opens no second tunnel
