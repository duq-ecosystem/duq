## ADDED Requirements

### Requirement: A green master is deployed and verified
After the image of commit `H` is published, and only while `H` is the head of `master`, the pipeline SHALL deploy it
to the production server by running `duq deploy H` there, and SHALL verify there that `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` return 200 with `version` equal to `H`. The
deployment SHALL be the last step of the job that checks and publishes `H`. The run SHALL fail when a step or a
verification fails. Deployments SHALL NOT overlap.

#### Scenario: Pipeline: green push is deployed
- **WHEN** a commit with hash `H` is pushed to `master`, its checks pass, and it is still the head of `master`
- **THEN** the run's deployment step is green
- **AND** on the production server `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` both report `"version":"H"`

## REMOVED Requirements

### Requirement: Master is deployed and verified
**Reason**: Its scenario `Pipeline: deployment key runs nothing but a deployment` probed, on every push, a setting of
the server that no deployment changes; the project owner decided to remove the probe.
**Migration**: The requirement `A green master is deployed and verified` keeps the rest of it word for word.
