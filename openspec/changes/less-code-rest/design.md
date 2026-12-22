## Decisions

- **D-1** `Plain.ask` makes a channel of one answer and starts one read of a line for it, then waits for the answer
  or for the end of the context, as before. `Plain` holds the reader and the two writers only.
- **D-2** `Bridge.Offer` fills `names` in its loop and builds `&mcp.Tool{...}` in the loop that calls `AddTool`.
