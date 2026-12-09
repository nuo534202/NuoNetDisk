import { api } from "./api";
import type { ActivityEntry, BatchItemType, DriveShortcut, Page, StorageUsage } from "../types";

export function pageQuery(offset: number, limit: number) {
  return new URLSearchParams({ offset: String(offset), limit: String(limit) });
}

export const driveService = {
  favorites: (offset: number, limit: number) =>
    api.get<Page<DriveShortcut>>(`/favorites?${pageQuery(offset, limit)}`),
  recent: (offset: number, limit: number) =>
    api.get<Page<DriveShortcut>>(`/recent?${pageQuery(offset, limit)}`),
  setFavorite: (kind: BatchItemType, id: string, favorite: boolean) => {
    const path = `/favorites/${kind}/${id}`;
    return favorite ? api.post<void>(path) : api.del<void>(path);
  },
  activity: (offset: number, limit: number) =>
    api.get<Page<ActivityEntry>>(`/activity?${pageQuery(offset, limit)}`),
  adminActivity: (offset: number, limit: number) =>
    api.get<Page<ActivityEntry>>(`/admin/activity?${pageQuery(offset, limit)}`),
  storage: () => api.get<StorageUsage>("/user/me/storage"),
  userStorage: (userId: string) => api.get<StorageUsage>(`/admin/users/${userId}/storage`),
  setQuota: (userId: string, quotaBytes: number | null) =>
    api.patch<StorageUsage>(`/admin/users/${userId}/storage`, { quota_bytes: quotaBytes }),
};
