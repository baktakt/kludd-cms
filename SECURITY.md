# Security Policy

## Supported versions

Security fixes are applied to the latest release on the default branch.

## Reporting a vulnerability

Please do not open a public issue for a suspected vulnerability.

Report it privately through the repository's security advisory form (Security → Report a vulnerability). Include:

- a description of the issue
- steps to reproduce
- the affected version or commit
- any suggested fix, if you have one

You should receive an acknowledgement within a few days. Please give maintainers a reasonable window to investigate before any public disclosure.

## Scope

Examples of issues we want to hear about:

- authentication bypass on the management, preview, or MCP endpoints
- path traversal or unexpected file access in the data directory
- denial of service that is cheap to trigger and expensive to absorb
- injection into stored content that later executes in a client

The delivery API is read-only. When no delivery key is configured, published content is intentionally public.

## Hardening notes for operators

- Set a strong `KLUDD_API_KEY`. The management API and HTTP MCP endpoint refuse requests without it.
- Bind `kludd serve` to localhost unless a reverse proxy terminates TLS and authentication.
- Set `KLUDD_DELIVERY_KEY` if published content should not be world-readable.
- Keep the data directory readable only by the service account.
