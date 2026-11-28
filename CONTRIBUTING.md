# Contributing

Thanks for helping improve Nightcat. Keep changes focused, document configuration changes, and avoid adding dependencies without a clear need.

## Before opening a pull request

- Format Go code with `gofmt`.
- Run `go vet ./...` and `go test ./...`.
- Run `go build ./...`.
- Update the README or deployment/security docs when behavior or configuration changes.
- Never include credentials, production configuration, or real customer traffic.

Report security issues privately using GitHub's **Report a vulnerability** feature. See `SECURITY.md`.
