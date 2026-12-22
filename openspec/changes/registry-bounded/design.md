## Decisions

- **D-1** `registry.New(transport, base, limit, body, timeout)` keeps the bound. `get` decodes the response through
  `http.MaxBytesReader(nil, resp.Body, body)`; a decoding that ends with `*http.MaxBytesError` returns no value and
  `fmt.Errorf("the registry answered with more than %d bytes: %w", body, connectors.ErrTooLarge)`.
- **D-2** The composition root passes `int64(cfg.BodyLimit)`, which the configuration refuses when it is not above
  zero.
- **D-3** The manager tells the error as it tells any failure of the registry: after `<server> did not connect: `
  for a connection, and in the line of a search.
