# peeringdb-mcp

A read-only [MCP](https://modelcontextprotocol.io) server for
[PeeringDB](https://www.peeringdb.com). Every user brings their own PeeringDB API
key; a read-only key is recommended.

## Quick start

Local client over stdio:

```json
{
  "mcpServers": {
    "peeringdb": {
      "command": "docker",
      "args": ["run", "--rm", "-i", "-e", "PEERINGDB_API_KEY", "ghcr.io/level66network/peeringdb-mcp"],
      "env": { "PEERINGDB_API_KEY": "your key" }
    }
  }
}
```

Streamable HTTP on `/mcp`, health check on `/healthz`:

```sh
export MCP_AUTH_TOKEN=$(openssl rand -hex 32)
docker run --rm -p 127.0.0.1:8080:8080 \
  -e MCP_LISTEN=:8080 -e MCP_AUTH_TOKEN \
  ghcr.io/level66network/peeringdb-mcp
```

HTTP clients send `Authorization: Bearer <MCP_AUTH_TOKEN>` and their key in
`X-PeeringDB-API-Key`. Or build the binary with `make build`.

Images are tagged `latest` and, for releases, `vYY.MM.XX` (year, month,
number).

Each release also has binaries for Linux (amd64, arm64) and macOS (arm64) on its
[releases page](https://github.com/level66network/peeringdb-mcp/releases), with
`SHA256SUMS` and a build attestation. Check one with:

```sh
sha256sum --check --ignore-missing SHA256SUMS
gh attestation verify peeringdb-mcp_vYY.MM.XX_linux_amd64.tar.gz --repo level66network/peeringdb-mcp
```

## Tools

| Tool | Answer |
|---|---|
| `lookup_network` | Network details, peering policy and how current the data is |
| `network_exchanges` | A network's exchange ports |
| `common_exchanges` | Exchanges two networks share |
| `common_facilities` | Facilities two networks share |
| `lookup_ix` | Exchange details |
| `ix_members` | Members of an exchange, optionally largest port capacity first |
| `search` | Networks and exchanges by name |
| `search_facilities` | Data centres by name, city or country, most networks first |
| `facility_presence` | Carriers, exchanges and networks in one data centre |
| `network_facilities` | Data centres of one network |
| `ix_facilities` | Data centres of one exchange |
| `network_contacts` | A network's contacts |

## Configuration

| Variable | Flag | Meaning |
|---|---|---|
| `PEERINGDB_URL` | `-url` | Default `https://www.peeringdb.com`. Plain HTTP only for loopback. |
| `PEERINGDB_API_KEY` | | API key for stdio. Not allowed with a listen address. |
| `PEERINGDB_DISABLE_CONTACTS` | `-disable-contacts` | Leave out `network_contacts` |
| `MCP_LISTEN` | `-listen` | Serve HTTP on this address instead of stdio |
| `MCP_AUTH_TOKEN` | | Bearer token for HTTP clients, at least 16 characters |
| | `-allow-unauthenticated` | Allow a non-loopback listener without a token |

## Limits

The server sends at most 38 requests a minute per key, below
[PeeringDB's limit of 40](https://docs.peeringdb.com/howto/work_within_peeringdbs_query_limits/).
Answers are cached in memory for 15 minutes, separately for each key.

These limits are per key. At most 1024 keys are tracked at once, and new ones are
refused beyond that until others have been idle for a minute. Whoever can reach
the HTTP server can still rotate made-up keys, send requests from its address
and occupy all 8 request slots, so restrict who can connect.

## Security

- Results, including contacts, go to your MCP client's model provider.
- PeeringDB text is written by its users and may try to instruct the model.
  Invisible characters are removed; the content is not filtered.
- The server speaks plain HTTP and requests carry API keys. Put TLS in front of
  it outside a trusted network.
- API keys are never logged.

Use of the data is subject to the
[PeeringDB acceptable use policy](https://www.peeringdb.com/aup). This project is
not affiliated with PeeringDB.

## License

[MIT](LICENSE). Dependencies: [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).
Contributions: [CONTRIBUTING.md](CONTRIBUTING.md).
