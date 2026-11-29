package core

import (
	"fmt"
	"strings"
)

func allowCall(def ToolDefinition, call Call, settings Settings) error {
	if call.Channel == ChannelMCP {
		if !settings.MCPEnabled {
			return fmt.Errorf("MCP is disabled")
		}
		switch def.Permission {
		case PermissionRead:
			return nil
		case PermissionSnapshotWrite:
			if !settings.MCPWriteExposed {
				return fmt.Errorf("MCP write tools are not exposed")
			}
			return nil
		default:
			return fmt.Errorf("MCP write tools are not exposed")
		}
	}
	if settings.Disabled {
		return fmt.Errorf("AI is disabled")
	}
	if settings.ReadOnly && def.Permission != PermissionRead {
		return fmt.Errorf("AI is read-only")
	}
	token := strings.TrimSpace(call.ConfirmTok)
	switch def.Permission {
	case PermissionRead:
		return nil
	case PermissionSnapshotWrite:
		return fmt.Errorf("snapshot write tools are restricted to MCP channel")
	case PermissionWritePreview:
		// Chat-loop models must not apply; human confirm uses the action channel.
		if token != "" && call.Channel == ChannelChat && !settings.WriteEnabled && !settings.LowRiskDirectWrite {
			return fmt.Errorf("agent write permission is disabled")
		}
		return nil
	case PermissionWriteApply:
		if token == "" && !settings.LowRiskDirectWrite {
			return fmt.Errorf("%w", ErrConfirmRequired)
		}
		if call.Channel == ChannelChat && !settings.WriteEnabled && !settings.LowRiskDirectWrite {
			return fmt.Errorf("agent write permission is disabled")
		}
		return nil
	default:
		return fmt.Errorf("unknown permission %q", def.Permission)
	}
}
