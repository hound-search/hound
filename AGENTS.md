# Repository guidelines

- In almost all cases, use the `poop` library for returned errors. When propagating an existing error, use `poop.Chain(err)` to preserve the causal chain. See `internal/vcs/walk.go` for examples.
- Run `make fmt` to apply automated formatting to all changes.
- Verify all changes by running both `make` and `make validate`.
