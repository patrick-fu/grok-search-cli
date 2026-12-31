# Security policy

## Reporting a vulnerability

Report vulnerabilities privately through GitHub Security Advisories. Do not
include access tokens, refresh tokens, API keys, callback URLs, credential
files, or unredacted request headers in an issue or discussion.

For public issue, pull request, and comment text, use synthetic values or
`[REDACTED]`. Do not include cookies, full credential JSON, usernames, absolute
paths, real search queries or answers, or `request_id` values. Error examples
should keep only stable fields needed to reproduce the behavior (for example,
the typed error code, client-facing message, retryability, and optional HTTP
status).

## Credential-handling boundary

Grok Search opens the credential store read-only. On local expiry it may
start the installed Grok Build CLI for silent renewal and then repeat its
secure file checks. An explicit `--auth-file` disables that step.

The following operations are prohibited.

- Printing or returning credentials.
- Copying credentials into another store.
- Handling refresh tokens, writing credentials, or starting interactive login.
- Sending OAuth credentials to a configurable or non-xAI origin.
- Including credentials in logs, errors, diagnostics, or test fixtures.

Authentication failures should return a typed error that directs the user to
the official `grok login` flow.
