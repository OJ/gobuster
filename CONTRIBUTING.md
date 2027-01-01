# Contributing to Gobuster

Thanks for helping to improve Gobuster!

> [!IMPORTANT]
> **Always target the `dev` branch with your pull request.** All development happens on `dev`. GitHub preselects the repository's default branch as the base, so change it to `dev` when opening the pull request.

## Workflow

1. Fork the repository and clone your fork.
2. Create your branch from an up-to-date `dev`:

   ```bash
   git remote add upstream https://github.com/OJ/gobuster.git
   git fetch upstream
   git switch -c my-change upstream/dev
   ```

3. Make your changes and add tests where applicable.
4. Run the checks described below.
5. Push your branch and open a pull request against `dev`.

If you already opened a pull request against the wrong branch, click **Edit** next to its title and change the base branch to `dev`. If unrelated commits show up afterwards, rebase your branch onto `dev`.

For larger changes, please open an issue first so the approach can be discussed before you invest time in it.

## Development

You need a current Go version (see [go.mod](go.mod) for the minimum), [Task](https://taskfile.dev) and [golangci-lint](https://golangci-lint.run). The race detector used by `task test` also requires a C compiler.

| Command | Purpose |
| --- | --- |
| `task build` | Format, vet and build the Linux binary |
| `task windows` | Format, vet and build the Windows binary |
| `task test` | Run all tests with the race detector and coverage |
| `task lint` | Run `golangci-lint` and tidy the Go modules |

Run `task test` and `task lint` before opening a pull request. Tasks can modify source files, `go.mod` and `go.sum`, so review the resulting diff before committing.

## Code guidelines

- Write idiomatic Go. Formatting is handled by `gofumpt`, which runs as part of `task check`.
- Keep command-line handling in `cli/`, shared functionality in `libgobuster/` and mode-specific logic in the package of that mode, for example `gobusterdir/`.
- Add context to returned errors.
- Add focused tests for new behavior and bug fixes. Place them next to the code in `*_test.go` files and prefer table-driven tests.

## Pull requests

- Keep pull requests focused on one topic and don't mix refactoring with behavioral changes.
- Use short, imperative commit subjects, for example `dns: handle wildcard timeout`.
- Explain the problem and your solution, and link related issues.
- Mention any user-visible changes, such as new or changed command-line flags, and update the [README](README.md) if needed.
- Include example output if you change the output format.
- Make sure all CI checks pass.
