# 0093. Serve one vault per read-only MCP process

## Context

A local client that can launch a Model Context Protocol server can look up
evidence without giving its model shell access. [GBrain](https://github.com/garrytan/gbrain#readme)
uses local retrieval and backlinks with synthesis in the client.
[MCPVault](https://github.com/bitbonsai/mcpvault/blob/b5adb21c44607bed1589d71191b2e1cf91b2b01a/src/createServer.ts#L281-L307)
lets a client inspect an outline before reading lines.
[zk](https://github.com/jamesl33/zk/blob/e01b76018bb630aa93cd3427c11028771b713695/cmd/mcp/mcp.go#L35-L165)
registers tools through the Go SDK.

Track already has search and [pinned evidence](0077-pinned-source-versions.md).
Wrapping CLI commands directly would carry over their other behaviors. A
named vault scopes CLI search, but title resolution can follow a registered
qualifier and backlinks can return external sources. Opening an index can
migrate it. Parsing a legacy note can create a metadata sidecar.

## Decision

Use the Go MCP SDK over stdio in `track mcp`. Fix the vault at startup.
Register only [five read operations](../spec/agent-workflows.md#read-only-clients)
and call the Go engine directly. Keep maintenance, writes and client setup
outside the protocol. A tool annotation alone cannot enforce this boundary.

Use one read-only SQLite snapshot per discovery request. Read working bytes
and saved evidence by ID relative to the open vault root. Share heading ranges,
selection and saved record validation with the CLI. Let clients choose a
version from a bounded list of summaries and check the full body hash when
quoting a passage. The model can explain what changed without having to
receive every saved body.

## Consequences

A new search can see a separate refresh. A search hit, a working file and a
saved version may all differ. An empty backlink list only describes the current
index. The operator must trust the selected vault, its existing cache and the
client. Flags describe content and provide no access control. Use separate
processes for separate vaults and retain the server identity with a citation.
