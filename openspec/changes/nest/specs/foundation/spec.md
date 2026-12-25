## MODIFIED Requirements

### Requirement: The inbound HTTP adapter owns the routes
`internal/api` SHALL import the standard library, `internal/programs`, `internal/nest`, and `internal/nodes`, and be imported only by `cmd/duq`, which SHALL name no route. The handler `Core` SHALL serve `GET /health`, `GET /nest`, and `GET /nodes/{name}`, and `internal/api` SHALL serve nothing else.

#### Scenario: Pipeline: The handler of the core serves its two routes and no other
- **WHEN** the handler `Core` returns, built on nest and nodes in memory, is asked `GET /health`, `GET /nest`, `GET /nodes/ghost`, and `GET /other`
- **THEN** it answers 200 on `/health` and `/nest` (when connected), 404 with `{"error":"node not found"}` on `/nodes/ghost`, and 404 on `/other`, each with an `X-Request-Id`
