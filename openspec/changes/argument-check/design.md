## Decisions

- **D-1** `internal/toolschema.Check(schema, arguments json.RawMessage) (reason string, err error)`, the body of
  the discovery's check after `honest-failures`; `err` is a schema that cannot be read. It imports the standard
  library and `jsonschema-go`; depguard allows it to `internal/discovery` and `internal/connectors/manager`.
- **D-2** The literals of the managing tools' schemas gain `"additionalProperties": false` and `"minLength": 1`
  on every required string. `wrongArguments` is deleted; the provider answers a refused call with the tool's name
  and the reason.
- **D-3** Order: after `honest-failures` is on `master`.
