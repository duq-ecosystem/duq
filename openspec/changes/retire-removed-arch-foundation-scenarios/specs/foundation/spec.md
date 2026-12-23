## REMOVED Requirements

### Requirement: Master builds the CI environment image of its merge groups
**Reason**: `ci-two-minutes` removed `.github/workflows/environment.yaml`, `.github/actions/environment/action.yaml`, and `build/ci/Dockerfile` (`duq-ci` / `duq-ci-cache`) and unified all CI/CD into `.github/workflows/ci.yaml`.
**Migration**: None; `.github/workflows/ci.yaml` runs all checks directly on GitHub-hosted runners with Go build/module caches.
