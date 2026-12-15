import { api } from "./api";
import type { Tag, TagColor } from "../types";

export const tagService = {
  list: () => api.get<{ items: Tag[] }>("/tags"),
  create: (name: string, color: TagColor) => api.post<Tag>("/tags", { name, color }),
  update: (tagId: string, data: { name?: string; color?: TagColor }) =>
    api.patch<Tag>(`/tags/${tagId}`, data),
  delete: (tagId: string) => api.del<void>(`/tags/${tagId}`),
  fileTags: (fileId: string) => api.get<{ items: Tag[] }>(`/files/${fileId}/tags`),
  setFileTags: (fileId: string, tagIds: string[]) =>
    api.put<{ items: Tag[] }>(`/files/${fileId}/tags`, { tag_ids: tagIds }),
  folderTags: (folderId: string) => api.get<{ items: Tag[] }>(`/folders/${folderId}/tags`),
  setFolderTags: (folderId: string, tagIds: string[]) =>
    api.put<{ items: Tag[] }>(`/folders/${folderId}/tags`, { tag_ids: tagIds }),
};
