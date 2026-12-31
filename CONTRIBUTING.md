# Contributing to Nano

Thank you for your interest in contributing to Nano! This document explains our development setup, coding standards, and pull request workflow.

## Getting Started

1. Fork the repository on GitHub and clone your fork locally.
2. Ensure you have [Go 1.26+](https://go.dev/dl/) installed.
3. Read [README.md](./README.md) to get familiar with the project structure and packages.

## Building and Testing

Run the standard verification checks locally before opening a pull request:

```bash
# Check formatting
gofmt -l .

# Run static analysis and linting
make vet
make lint

# Build all packages and examples
make build

# Run the full test suite with the race detector
make test
```

You can also run the full verification script via `./tests/integration_test.sh`.

### Updating Dependencies

Nano manages dependencies with Go modules. After updating imports or versions in `go.mod`, run:

```bash
go mod tidy
```

## Pull Request Workflow

1. Create a focused topic branch from `main`.
2. Keep pull requests small, cohesive, and scoped to a single concern.
3. Add or update unit tests (including `-race` coverage for concurrent code) for every bug fix or new feature.
4. Ensure `gofmt -l .`, `go vet ./...`, `golangci-lint run ./...`, and `go test -race -count=1 ./...` all pass.
5. Open a pull request against `main` using the PR template. Pull requests are merged using **Squash and Merge** to keep a clean, linear commit history.

## Code Style

Nano follows standard Go community conventions:

- [Effective Go](https://go.dev/doc/effective_go)
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- Write all code comments, package docs, identifiers, and documentation in clear, idiomatic English.
- Document every exported type, function, method, constant, and variable using Go doc comments starting with the symbol's name.

## Commit Message Format

Use clear, imperative, single-line subjects in Conventional Commits style (70 characters or fewer), optionally followed by a blank line and a concise explanation of *why* the change was made:

```text
<type>(<scope>): <concise summary>

Optional body wrapped at 80 characters explaining the motivation and design
choices behind the change.
```

Common types include `feat`, `fix`, `refactor`, `docs`, `test`, `perf`, `build`, and `chore`.
