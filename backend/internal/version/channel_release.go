//go:build release

package version

// Channel matches -tags release builds (user data directory defaults).
const Channel = "release"

// MCPServerName identifies this build in MCP handshakes and client configuration.
const MCPServerName = "Curated-mcp"
