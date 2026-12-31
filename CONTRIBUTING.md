# Contributing

Thank you for helping improve kludd-cms. This document explains how to set up a development environment and what the project expects from a change.

## Development setup

1. Install Go 1.22 or later.
2. Clone the repository.
3. Run the tests:

```bash
go test ./...
go vet ./...
```

4. Build the binary:

```bash
make build
```

No other toolchain is required for the Go server. Do not add a `require` block to `go.mod`.

The optional JavaScript client in `clients/js` needs Node 18 or later:

```bash
make client-test
```

That client may use npm development tools such as TypeScript. It must keep zero runtime dependencies.

## Zero-dependency rule

kludd-cms uses the Go standard library only. That includes the HTTP stack, JSON, image codecs, cryptography, and the MCP server.

Why:

- `go install` and offline builds stay simple.
- The supply chain stays small.
- The binary stays static and easy to audit.
- Contributors can read every imported package in the standard library.

If a feature seems to need a third-party module, open an issue first. The usual answers are: implement a smaller version with the standard library, or leave the feature for a later design discussion.

## Coding style

- Follow standard Go style. Run `gofmt` before you commit.
- Keep packages focused. Put I/O behind `internal/storage`. Put use cases in `internal/cms`. Keep HTTP and MCP as adapters.
- Export only what another package needs.
- Write comments for exported names and for non-obvious behavior.
- Prefer clear names over abbreviations.
- Do not log secrets or API keys.

## Tests

- Add or update tests with behavior changes.
- `go test ./...` and `go vet ./...` must pass.
- Prefer table tests for validation and query cases.
- Use `t.TempDir()` for store and cache tests.
- HTTP tests should use `httptest`.

## Commits and pull requests

- Keep commits focused. One logical change per commit is easier to review.
- Write commit messages in English, in the imperative mood: `Add delivery field filters`.
- Describe why the change exists, not only what files moved.
- Open a pull request against `main`.
- Fill in the pull request template.
- Link related issues.
- Do not mix unrelated refactors into a feature change.

## Reporting bugs and proposing features

Use the issue templates. Include the command you ran, the version (`kludd version`), and a minimal reproduction when you can.

## Code of conduct

Participation is governed by [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
