import { portableLibrary } from "@/api/portable-library"
import type {
  BackupFileInspectionDTO,
  BackupManifestDTO,
  BackupRestorePreflightDTO,
  BackupVerificationDTO,
  LibraryHealthRepairDTO,
  LibraryHealthReportDTO,
  StartLibraryHealthActionBody,
  StartLibraryHealthRepairBody,
  TaskDTO,
} from "@/api/types"
import { api } from "@/api/endpoints"
import type { LibraryMaintenanceContract } from "@/services/contracts/library/maintenance-contract"

export function createWebLibraryMaintenance(): LibraryMaintenanceContract {
  return {
    portableLibrary,

    async latestBackup(): Promise<string> {
      return (await api.latestBackup()).backupPath
    },

    async inspectBackupFile(file: File): Promise<BackupFileInspectionDTO> {
      return api.inspectBackupFile(file)
    },

    async createBackup(destinationPath: string): Promise<BackupManifestDTO> {
      return api.createBackup({ destinationPath: destinationPath.trim() })
    },

    async verifyBackup(backupPath: string): Promise<BackupVerificationDTO> {
      return api.verifyBackup({ backupPath: backupPath.trim() })
    },

    async preflightBackupRestore(backupPath: string): Promise<BackupRestorePreflightDTO> {
      return api.preflightBackupRestore({ backupPath: backupPath.trim() })
    },

    async scanLibraryHealth(): Promise<LibraryHealthReportDTO> {
      return api.scanLibraryHealth()
    },

    async startLibraryHealthRepair(body: StartLibraryHealthRepairBody): Promise<LibraryHealthRepairDTO> {
      return api.startLibraryHealthRepair(body)
    },

    async getLibraryHealthRepair(repairId: string): Promise<LibraryHealthRepairDTO> {
      return api.getLibraryHealthRepair(repairId.trim())
    },

    async startLibraryHealthAction(body: StartLibraryHealthActionBody): Promise<TaskDTO> {
      return api.startLibraryHealthAction(body)
    },

    async listMetadataScrapeBatches(params) {
      return api.listMetadataScrapeBatches(params)
    },

    async getMetadataScrapeBatch(batchId) {
      return api.getMetadataScrapeBatch(batchId)
    },

    async revertMetadataScrapeBatch(batchId, changeIds) {
      return api.revertMetadataScrapeBatch(batchId, changeIds)
    },

    async listFileRecoveryCandidates() {
      return api.listFileRecoveryCandidates()
    },

    async confirmFileRecoveryCandidate(candidateId) {
      return api.confirmFileRecoveryCandidate(candidateId)
    },

    async rejectFileRecoveryCandidate(candidateId) {
      return api.rejectFileRecoveryCandidate(candidateId)
    },
  }
}
