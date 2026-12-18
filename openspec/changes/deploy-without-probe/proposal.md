## Why

Before every deployment the pipeline asked the server to run `id` with the deployment key, to see that the key runs
nothing but `duq deploy`. The key's restriction is set once on the server and no deployment changes it, so the probe
checked the same setting on every push. The project owner decided to remove it.

## What Changes

- The step Deploy of the pipeline no longer runs `id` with the deployment key; it runs `duq deploy <hash>` only.
- The scenario `Pipeline: deployment key runs nothing but a deployment` of `foundation` is removed; OpenSpec drops a scenario only with its requirement, so the requirement `Master is deployed and verified` is removed and its text returns unchanged as `A green master is deployed and verified`.
- Unchanged: the key's restriction on the server, `duq deploy` refusing anything but a commit hash, the check that the
  commit is still the head of `master`, and the verification of the deployed version.

## What is stored

Nothing.

## What is deliberately absent

- No other check takes the probe's place.
