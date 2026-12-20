//go:build !release

package version

// Channel matches default go run / non-release builds (repo-relative data paths).
const Channel = "dev"

// MCPServerName identifies this build in MCP handshakes and client configuration.
const MCPServerName = "curated-dev-mcp"
