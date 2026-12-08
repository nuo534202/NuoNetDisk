import { api, getDownloadUrl } from "./api";
import type { BatchItem, BatchResult } from "../types";

export const batchService = {
  delete: (items: BatchItem[]) =>
    api.post<BatchResult>("/batch/delete", { items }),

  move: (items: BatchItem[], destinationFolderId: string | null) =>
    api.post<BatchResult>("/batch/move", {
      items,
      destination_folder_id: destinationFolderId,
    }),

  archiveUrl: (fileIds: string[], folderIds: string[]) => {
    const params = new URLSearchParams();
    if (fileIds.length > 0) params.set("files", fileIds.join(","));
    if (folderIds.length > 0) params.set("folders", folderIds.join(","));
    return getDownloadUrl(`/batch/archive?${params.toString()}`);
  },
};
