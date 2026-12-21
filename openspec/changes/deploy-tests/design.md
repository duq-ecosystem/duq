## Context

`duq deploy` pulls an image, replaces the program and runs the installer. The pipeline runs it on the production
installation at every green push to `master` and verifies the version the installation reports.

## Goals / Non-Goals

Goal: no test of the deployment. Non-goal: any change of `duq deploy` or of the pipeline.

## Decisions

### D-1. The tests removed

The two tests of `cmd/duq` that run the program with the argument `deploy`, and the file `test/compose/deploy_test.go`.
A helper left without a user is removed with them.

### D-2. The rule

`AGENTS.md`, under **Never**: a test of `duq deploy`. The row of `test/compose` no longer names the deployment.

## Risks / Trade-offs

A defect of the refusals of `duq deploy` is found on the production installation, not by the pipeline's checks. The
owner accepts it.

## Migration Plan

None.

## Open Questions

None.
