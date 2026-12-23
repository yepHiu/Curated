import type { portableLibrary } from "@/api/portable-library"
import type {
  BackupFileInspectionDTO,
  BackupManifestDTO,
  BackupRestorePreflightDTO,
  BackupVerificationDTO,
  FileRecoverySnapshotDTO,
  LibraryHealthRepairDTO,
  LibraryHealthReportDTO,
  MetadataScrapeBatchDetailDTO,
  MetadataScrapeBatchListDTO,
  MovieFileRecoveryCandidateDTO,
  RevertMetadataScrapeResultDTO,
  StartLibraryHealthActionBody,
  StartLibraryHealthRepairBody,
  TaskDTO,
} from "@/api/types"

export interface LibraryMaintenanceContract {
  portableLibrary: typeof portableLibrary
  latestBackup(): Promise<string>
  inspectBackupFile(file: File): Promise<BackupFileInspectionDTO>
  createBackup(destinationPath: string): Promise<BackupManifestDTO>
  verifyBackup(backupPath: string): Promise<BackupVerificationDTO>
  preflightBackupRestore(backupPath: string): Promise<BackupRestorePreflightDTO>
  scanLibraryHealth(): Promise<LibraryHealthReportDTO>
  startLibraryHealthRepair(body: StartLibraryHealthRepairBody): Promise<LibraryHealthRepairDTO>
  getLibraryHealthRepair(repairId: string): Promise<LibraryHealthRepairDTO>
  startLibraryHealthAction(body: StartLibraryHealthActionBody): Promise<TaskDTO>
  /** REQ-0072: list scrape batches for review inside Library Health. */
  listMetadataScrapeBatches(params?: { limit?: number; offset?: number }): Promise<MetadataScrapeBatchListDTO>
  /** REQ-0072: get one scrape batch with field-level diffs and protected skips. */
  getMetadataScrapeBatch(batchId: string): Promise<MetadataScrapeBatchDetailDTO>
  /** REQ-0072: revert selected or all applied changes in a scrape batch. */
  revertMetadataScrapeBatch(batchId: string, changeIds?: string[]): Promise<RevertMetadataScrapeResultDTO>
  /** REQ-0073/0074: list vanished files and recovery candidates. */
  listFileRecoveryCandidates(): Promise<FileRecoverySnapshotDTO>
  /** REQ-0074: confirm relinking a vanished file record to a candidate path. */
  confirmFileRecoveryCandidate(candidateId: string): Promise<MovieFileRecoveryCandidateDTO>
  /** REQ-0074: reject a recovery candidate, preserving both records independently. */
  rejectFileRecoveryCandidate(candidateId: string): Promise<{ id: string; status: string }>
}
