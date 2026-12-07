# Contributing

Issues and pull requests are welcome. For a larger change, open an issue first.

You need the Go version named in `go.mod`. CI runs:

```sh
make lint vuln test build
```

- Add a test for every change in behaviour. Tests use fake servers; they need no
  API key and must not query peeringdb.com.
- Use documentation values in tests and examples: AS64496-64511, 192.0.2.0/24,
  2001:db8::/32, example.net.
- After changing dependencies, run `make notices` and commit
  `THIRD_PARTY_NOTICES`.
- Commit messages follow `type: description` (`feat`, `fix`, `refactor`, `docs`,
  `test`, `chore`, `perf`, `ci`).
- Never include API keys, tokens or real contact data, in code or in issues.

Contributions are accepted under the terms in [LICENSE](LICENSE) (MIT).
