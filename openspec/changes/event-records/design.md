## Decisions

- **D-1** `events.go` declares the fields of `approval.Pending` and the status as the event's own fields with the
  JSON names stored today; two small functions map to and from `approval.Pending` and `channel.ApprovalStatus`.
- **D-2** The test of the first scenario is written first and passes on the present code (a regression test); the
  literal JSON is copied from what the present code marshals.
