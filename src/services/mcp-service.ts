import { webMCPService } from "./adapters/web/web-mcp-service"
import { mockMCPService } from "./adapters/mock/mock-mcp-service"

export const useMCPService = () => (import.meta.env.VITE_USE_WEB_API === "true" ? webMCPService : mockMCPService)
