import { api, getDownloadUrl, uploadFileWithProgress } from "./api";
import { pageQuery } from "./drive";
import type {
  File as AppFile,
  FileVersion,
  PaginatedResponse,
  TeamFolder,
  TeamFolderPermissions,
  TeamMember,
  TeamSpace,
} from "../types";

export interface TeamFolderPermissionInput {
  user_id: string;
  role: "editor" | "viewer";
}

export const teamService = {
  spaces: (offset = 0, limit = 20) =>
    api.get<PaginatedResponse<TeamSpace>>(
      `/team-spaces?${pageQuery(offset, limit)}`,
    ),

  createSpace: (name: string, description: string) =>
    api.post<TeamSpace>("/team-spaces", { name, description }),

  getSpace: (spaceId: string) => api.get<TeamSpace>(`/team-spaces/${spaceId}`),

  updateSpace: (
    spaceId: string,
    data: { name?: string; description?: string },
  ) => api.patch<TeamSpace>(`/team-spaces/${spaceId}`, data),

  deleteSpace: (spaceId: string) => api.del<void>(`/team-spaces/${spaceId}`),

  members: (spaceId: string, offset = 0, limit = 20) =>
    api.get<PaginatedResponse<TeamMember>>(
      `/team-spaces/${spaceId}/members?${pageQuery(offset, limit)}`,
    ),

  addMember: (spaceId: string, email: string, role: "editor" | "viewer") =>
    api.post<TeamMember>(`/team-spaces/${spaceId}/members`, { email, role }),

  updateMember: (spaceId: string, userId: string, role: "editor" | "viewer") =>
    api.patch<TeamMember>(`/team-spaces/${spaceId}/members/${userId}`, {
      role,
    }),

  removeMember: (spaceId: string, userId: string) =>
    api.del<void>(`/team-spaces/${spaceId}/members/${userId}`),

  leave: (spaceId: string) => api.post<void>(`/team-spaces/${spaceId}/leave`),

  folders: (
    spaceId: string,
    parentId: string | null,
    offset = 0,
    limit = 100,
  ) => {
    const query = new URLSearchParams(pageQuery(offset, limit));
    if (parentId) query.set("parent_id", parentId);
    return api.get<PaginatedResponse<TeamFolder>>(
      `/team-spaces/${spaceId}/folders?${query}`,
    );
  },

  createFolder: (spaceId: string, name: string, parentId: string | null) =>
    api.post<TeamFolder>(`/team-spaces/${spaceId}/folders`, {
      name,
      parent_folder_id: parentId,
    }),

  updateFolder: (
    spaceId: string,
    folderId: string,
    data: { name?: string; parent_folder_id?: string | null },
  ) =>
    api.patch<TeamFolder>(`/team-spaces/${spaceId}/folders/${folderId}`, data),

  deleteFolder: (spaceId: string, folderId: string) =>
    api.del<void>(`/team-spaces/${spaceId}/folders/${folderId}`),

  folderPermissions: (spaceId: string, folderId: string) =>
    api.get<TeamFolderPermissions>(
      `/team-spaces/${spaceId}/folders/${folderId}/permissions`,
    ),

  setFolderPermissions: (
    spaceId: string,
    folderId: string,
    inheritPermissions: boolean,
    members: TeamFolderPermissionInput[],
  ) =>
    api.patch<TeamFolderPermissions>(
      `/team-spaces/${spaceId}/folders/${folderId}/permissions`,
      { inherit_permissions: inheritPermissions, members },
    ),

  files: (
    spaceId: string,
    parentId: string | null,
    offset = 0,
    limit = 100,
  ) => {
    const query = new URLSearchParams(pageQuery(offset, limit));
    if (parentId) query.set("parent_id", parentId);
    return api.get<PaginatedResponse<AppFile>>(
      `/team-spaces/${spaceId}/files?${query}`,
    );
  },

  upload: (
    spaceId: string,
    parentId: string,
    file: File,
    onProgress?: (loaded: number, total: number) => void,
  ) => {
    const query = new URLSearchParams({ name: file.name, parent_id: parentId });
    return uploadFileWithProgress<AppFile>(
      `/team-spaces/${spaceId}/files?${query}`,
      file,
      onProgress,
    );
  },

  getFile: (spaceId: string, fileId: string) =>
    api.get<AppFile>(`/team-spaces/${spaceId}/files/${fileId}`),

  updateFile: (
    spaceId: string,
    fileId: string,
    data: { name?: string; parent_folder_id?: string | null },
  ) => api.patch<AppFile>(`/team-spaces/${spaceId}/files/${fileId}`, data),

  deleteFile: (spaceId: string, fileId: string) =>
    api.del<void>(`/team-spaces/${spaceId}/files/${fileId}`),

  downloadUrl: (spaceId: string, fileId: string) =>
    getDownloadUrl(`/team-spaces/${spaceId}/files/${fileId}/download`),

  previewUrl: (spaceId: string, fileId: string) =>
    getDownloadUrl(`/team-spaces/${spaceId}/files/${fileId}/preview`),

  versions: (spaceId: string, fileId: string, offset: number, limit: number) =>
    api.get<{ items: FileVersion[]; has_more: boolean }>(
      `/team-spaces/${spaceId}/files/${fileId}/versions?${pageQuery(offset, limit)}`,
    ),

  uploadVersion: (
    spaceId: string,
    fileId: string,
    file: File,
    onProgress: (loaded: number, total: number) => void,
  ) =>
    uploadFileWithProgress<FileVersion>(
      `/team-spaces/${spaceId}/files/${fileId}/versions`,
      file,
      onProgress,
    ),

  restoreVersion: (spaceId: string, fileId: string, number: number) =>
    api.post<FileVersion>(
      `/team-spaces/${spaceId}/files/${fileId}/versions/${number}/restore`,
    ),

  downloadVersionUrl: (spaceId: string, fileId: string, number: number) =>
    getDownloadUrl(
      `/team-spaces/${spaceId}/files/${fileId}/versions/${number}/download`,
    ),
};
