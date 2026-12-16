## MODIFIED Requirements

### Requirement: Master is deployed and verified
After the image of commit `H` is published, and only while `H` is the head of `master`, the pipeline SHALL deploy it
to the production server by running the install script of `H` there with that image, and SHALL verify there that
`GET /health` and `GET /nodes/<DUQ_NODE_NAME>` return 200 with `version` equal to `H`. The run SHALL fail when a step
or a verification fails. Deployments SHALL NOT overlap.

#### Scenario: Pipeline: green push is deployed
- **WHEN** a commit with hash `H` is pushed to `master`, its checks pass, and it is still the head of `master`
- **THEN** the run's deployment job is green
- **AND** on the production server `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` both report `"version":"H"`

#### Scenario: Pipeline: deployment key runs nothing but a deployment
- **WHEN** the deployment job connects to the production server with the deployment key and asks for the command `id`
- **THEN** the connection ends with a non-zero exit code and standard error equal to `deploy: not a commit hash`
