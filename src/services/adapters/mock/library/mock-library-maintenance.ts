import type { LibraryMaintenanceContract } from "@/services/contracts/library/maintenance-contract"

export function createMockLibraryMaintenance(): LibraryMaintenanceContract {
  return {
    portableLibrary: {
      async status() { throw new Error("Library migration requires Web API mode") },
      async resume() { return undefined },
      async run() { throw new Error("Library migration requires Web API mode") },
    },

    async latestBackup(): Promise<string> {
      return ""
    },

    async inspectBackupFile(): Promise<never> {
      throw new Error("Backup maintenance requires Web API mode")
    },

    async createBackup(): Promise<never> {
      throw new Error("Backup maintenance requires Web API mode")
    },

    async verifyBackup(): Promise<never> {
      throw new Error("Backup maintenance requires Web API mode")
    },

    async preflightBackupRestore(): Promise<never> {
      throw new Error("Backup maintenance requires Web API mode")
    },

    async scanLibraryHealth(): Promise<never> {
      throw new Error("Library health requires Web API mode")
    },

    async startLibraryHealthRepair(): Promise<never> {
      throw new Error("Library health repair requires Web API mode")
    },

    async getLibraryHealthRepair(): Promise<never> {
      throw new Error("Library health repair requires Web API mode")
    },

    async startLibraryHealthAction(): Promise<never> {
      throw new Error("Library health cleanup requires Web API mode")
    },

    async listMetadataScrapeBatches() {
      return { items: [], total: 0 }
    },

    async getMetadataScrapeBatch(batchId: string) {
      throw new Error(`Metadata scrape batch ${batchId} requires Web API mode`)
    },

    async revertMetadataScrapeBatch(): Promise<never> {
      throw new Error("Metadata scrape undo requires Web API mode")
    },

    async listFileRecoveryCandidates() {
      return { vanishedFiles: [], candidates: [] }
    },

    async confirmFileRecoveryCandidate(): Promise<never> {
      throw new Error("File recovery requires Web API mode")
    },

    async rejectFileRecoveryCandidate(): Promise<never> {
      throw new Error("File recovery requires Web API mode")
    },
  }
}
