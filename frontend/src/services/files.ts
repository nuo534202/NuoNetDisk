import { api, getDownloadUrl, uploadFileWithProgress } from "./api";
import { pageQuery } from "./drive";
import type {
  File as AppFile,
  FileVersion,
  MediaType,
  Page,
  PaginatedResponse,
} from "../types";

export type UploadConflictStrategy = "error" | "rename" | "replace" | "skip";

export const fileService = {
  list: (params?: {
    folder_id?: string;
    offset?: number;
    limit?: number;
    sort?: string;
    order?: string;
  }) => {
    const query = new URLSearchParams();
    if (params?.folder_id) query.set("folder_id", params.folder_id);
    if (params?.offset) query.set("offset", String(params.offset));
    if (params?.limit) query.set("limit", String(params.limit));
    if (params?.sort) query.set("sort", params.sort);
    if (params?.order) query.set("order", params.order);
    const qs = query.toString();
    return api.get<PaginatedResponse<AppFile>>(`/files${qs ? `?${qs}` : ""}`);
  },

  upload: (
    file: File,
    parentFolderId?: string,
    conflict: UploadConflictStrategy = "error",
  ) => {
    return fileService.uploadWithProgress(file, parentFolderId ?? null, undefined, conflict).promise;
  },

  uploadWithProgress: (
    file: File,
    parentFolderId: string | null,
    onProgress?: (loaded: number, total: number) => void,
    conflict: UploadConflictStrategy = "error",
  ) => {
    const query = new URLSearchParams({ name: file.name, conflict });
    if (parentFolderId) query.set("parent_folder_id", parentFolderId);
    return uploadFileWithProgress<AppFile>(`/files?${query}`, file, onProgress);
  },

  get: (fileId: string) => api.get<AppFile>(`/files/${fileId}`),

  media: (type?: MediaType, offset = 0, limit = 20) => {
    const query = new URLSearchParams();
    if (type) query.set("type", type);
    query.set("offset", String(offset));
    query.set("limit", String(limit));
    return api.get<PaginatedResponse<AppFile>>(`/media?${query}`);
  },

  downloadUrl: (fileId: string) => getDownloadUrl(`/files/${fileId}/download`),

  previewUrl: (fileId: string) => getDownloadUrl(`/files/${fileId}/preview`),

  update: (
    fileId: string,
    data: { name?: string; parent_folder_id?: string | null },
  ) => api.patch<AppFile>(`/files/${fileId}`, data),

  versions: (fileId: string, offset: number, limit: number) =>
    api.get<Page<FileVersion>>(
      `/files/${fileId}/versions?${pageQuery(offset, limit)}`,
    ),

  uploadVersion: (
    fileId: string,
    file: File,
    onProgress: (loaded: number, total: number) => void,
  ) =>
    uploadFileWithProgress<FileVersion>(
      `/files/${fileId}/versions`,
      file,
      onProgress,
    ),

  downloadVersionUrl: (fileId: string, number: number) =>
    getDownloadUrl(`/files/${fileId}/versions/${number}/download`),

  restoreVersion: (fileId: string, number: number) =>
    api.post<FileVersion>(`/files/${fileId}/versions/${number}/restore`),

  delete: (fileId: string) => api.del<void>(`/files/${fileId}`),
};
