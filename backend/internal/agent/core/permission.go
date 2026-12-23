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
		case PermissionAction:
			if !settings.MCPActionExposed {
				return fmt.Errorf("MCP Tier 2 action tools are disabled")
			}
			return nil
		default:
			return fmt.Errorf("MCP write tools are not exposed")
		}
	}
	if call.Channel != ChannelAction {
		return fmt.Errorf("unsupported tool channel")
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
	case PermissionAction:
		return fmt.Errorf("action tools are restricted to MCP channel")
	case PermissionWritePreview:
		return nil
	case PermissionWriteApply:
		if token == "" {
			return ErrConfirmRequired
		}
		return nil
	default:
		return fmt.Errorf("unknown permission %q", def.Permission)
	}
}
