## MODIFIED Requirements

### Requirement: Delegated task tools run through tool discovery and the approval gate
Every connected A2A session SHALL list `send_task` (`prompt` required; optional `task_id`, `context_id`, `metadata`), `get_task` (`task_id` required, `ReadOnly: true`), and `cancel_task` (`task_id` required), and SHALL implement `connectors.Instructed` summarizing the Agent Card. `send_task` and `cancel_task` SHALL default to `asks` while `get_task` SHALL default to `free` (`A-12`); streaming agents SHALL use `SendStreamingMessage`.

#### Scenario: Pipeline: Streaming send_task returns on acknowledgement and get_task and cancel_task inspect and stop the task
- **GIVEN** a connected streaming A2A agent whose execution stays in `working` until released or canceled, and a non-streaming A2A agent
- **WHEN** `send_task`, `get_task`, and `cancel_task` are called
- **THEN** streaming `send_task` returns immediately upon `submitted`/`working` with `task_id` and `context_id` while `get_task` advertises `ReadOnly == true` and `Instructions()` summarizes the Agent Card, `get_task` returns the live state and history/artifacts, `cancel_task` transitions the remote task to `canceled`, and non-streaming `send_task` returns the `SendMessage` result
