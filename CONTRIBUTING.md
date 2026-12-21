# Contributing

This repository follows the [HAMi contribution guide](https://github.com/Project-HAMi/HAMi/blob/master/CONTRIBUTING.md).

1. Open an issue first for anything larger than a small fix.
2. Fork the repository and create a branch from `master`.
3. Add a test that fails without your change, then run `make vet` and `go test -race ./...`.
4. Sign every commit with `git commit -s`.
5. Open a pull request against `master`. A reviewer from [OWNERS](OWNERS) looks at it.
