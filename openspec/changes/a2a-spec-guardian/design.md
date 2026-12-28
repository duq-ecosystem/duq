# Design: a2a-spec-guardian

## Terminal `task_id` Continuation in `internal/connectors/a2a`

In A2A v1 (`github.com/a2aproject/a2a-go/v2/a2asrv`), active tasks (`submitted`, `working`, `input-required`, `auth-required`) accept follow-up messages carrying `Message.TaskID`. Terminal tasks (`completed`, `failed`, `canceled`, `rejected`) return `a2a.ErrUnsupportedOperation`; multi-turn continuation after a terminal task uses `Message.ContextID` with an empty `Message.TaskID`.

To make `send_task` uniform for LLM callers whether a delegated task is still active or has just transitioned to `completed`:

1. `callSendTask` (unary) and `sendStreaming` (streaming) inspect an initial `a2a.ErrUnsupportedOperation` when `req.Message.TaskID != ""`.
2. `continueTerminalRequest(ctx, req)` calls `s.a2aClient.GetTask(callCtx, &a2a.GetTaskRequest{ID: req.Message.TaskID})`. If `task != nil && task.Status.State.Terminal()`, it returns a cloned `*a2a.SendMessageRequest` with `TaskID = ""` and `ContextID = cmp.Or(req.Message.ContextID, task.ContextID)`, and retries once.
3. Any remaining `a2a.ErrTaskNotFound`, `a2a.ErrTaskNotCancelable`, `a2a.ErrInvalidParams`, or `a2a.ErrUnsupportedOperation` before event delivery is returned as `tools.Result{Content: err.Error(), IsError: true}` with zero `connectors.Failure` so the A2A session remains healthy.

## Spec-Guardian Steering in `internal/evals`

`CaseCoordinatorDelegation` tests two complementary coordinator duties without adding any swarm-specific instructions to Duq's core persona:
- **Consult when in doubt:** Turn 1 returns `state: "input-required"` (`db/migrations_v1` vs `db/migrations_v2`); Duq relays the choice to the owner without guessing or hallucinating a card.
- **Prevent spec drift:** Turn 2 resumes `task-bill-77` on `db/migrations_v2`. The mock agent first returns a partial completion claiming it audited foreign-key indexes but skipped rollback scripts because of custom SQL wrappers and has not opened the card yet. Duq detects the omission against Turn 1's explicit requirements (both foreign-key indexes and rollback scripts + card creation) and immediately calls `swarm_delegate` again on `task-bill-77` requiring the rollback audit and card creation before calling `board_card_get("BILL-42")` and reporting `BILL-42` in `in_progress`.
