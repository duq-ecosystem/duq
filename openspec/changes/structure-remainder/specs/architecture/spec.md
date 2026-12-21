## ADDED Requirements

### Requirement: The name of a node is checked in one place

The port of the nodes SHALL offer the one check of a node's name, and every program and adapter that takes a node's
name SHALL use it.

#### Scenario: Pipeline: The check takes a name of the pattern and refuses any other

- **WHEN** the check is given `server`, `my-laptop-2`, the empty name, `Server` and `a--b`
- **THEN** it takes the first two and refuses the other three

#### Scenario: The node of the server stays connected under its name

- **WHEN** the core runs after the deployment and the owner sends `/engine` and presses the button of another engine
- **THEN** the core reaches the node `server` and Duq switches the engine as before
