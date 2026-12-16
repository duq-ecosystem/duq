# Security policy

## Supported versions

Duq has no releases. Every commit to `master` that passes the pipeline is published as the image
`ghcr.io/duq-ecosystem/duq:<commit>` and as `ghcr.io/duq-ecosystem/duq:latest`, which the install command uses. Only
the latest commit of `master` is supported; a fix is made there and reaches an installation when the install command
is run again.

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
