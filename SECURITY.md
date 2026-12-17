# Security policy

## Supported versions

Duq is released in versions `major.minor.patch.fix`. Each release is a GitHub release and the image
`ghcr.io/duq-ecosystem/duq:<version>`; the latest release is also `ghcr.io/duq-ecosystem/duq:latest`, which the
install command installs. Only the latest release is supported; a fix is made on `master` and reaches users in the next
release.

## Reporting a vulnerability

Do not open a public issue, discussion or pull request for a vulnerability. Report it privately through GitHub: on the
repository's Security tab, choose "Report a vulnerability".

Include:

- what an attacker can do and what they need for it (network access, a Telegram account, access to the server);
- the commit or image you tested;
- the steps to reproduce it, or a proof of concept;
- any fix you suggest.

## What happens next

The report is acknowledged in the private advisory, where the discussion continues. Once a fix is on `master`, the
advisory is published with credit to the reporter unless they ask otherwise.
