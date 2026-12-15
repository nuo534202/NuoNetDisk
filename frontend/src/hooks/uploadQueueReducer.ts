import type { UploadConflictStrategy } from "../services/files";

export type UploadStatus = "queued" | "uploading" | "success" | "error" | "canceled";

export interface UploadQueueItem {
  id: string;
  file: File;
  name: string;
  size: number;
  parentFolderId: string | null;
  conflict: UploadConflictStrategy;
  progress: number;
  status: UploadStatus;
  error?: string;
}

export type UploadQueueAction =
  | { type: "enqueue"; items: UploadQueueItem[] }
  | { type: "start"; id: string }
  | { type: "progress"; id: string; loaded: number; total: number }
  | { type: "success"; id: string }
  | { type: "failed"; id: string; message: string }
  | { type: "cancel"; id: string }
  | { type: "retry"; id: string }
  | { type: "dismiss"; id: string }
  | { type: "clearFinished" };

function updateItem(
  state: UploadQueueItem[],
  id: string,
  update: (item: UploadQueueItem) => UploadQueueItem
): UploadQueueItem[] {
  let changed = false;
  const next = state.map((item) => {
    if (item.id !== id) return item;
    const updated = update(item);
    if (updated !== item) changed = true;
    return updated;
  });
  return changed ? next : state;
}

export function uploadQueueReducer(
  state: UploadQueueItem[],
  action: UploadQueueAction
): UploadQueueItem[] {
  switch (action.type) {
    case "enqueue":
      return [...state, ...action.items];

    case "start":
      return updateItem(state, action.id, (item) =>
        item.status === "queued" ? { ...item, status: "uploading", progress: 0, error: undefined } : item
      );

    case "progress":
      return updateItem(state, action.id, (item) => {
        if (item.status !== "uploading") return item;
        const progress =
          action.total > 0 ? Math.min(100, Math.round((action.loaded / action.total) * 100)) : item.progress;
        return progress === item.progress ? item : { ...item, progress };
      });

    case "success":
      return updateItem(state, action.id, (item) =>
        item.status === "uploading" ? { ...item, status: "success", progress: 100, error: undefined } : item
      );

    case "failed":
      return updateItem(state, action.id, (item) => {
        if (item.status !== "uploading") return item;
        return { ...item, status: "error", error: action.message };
      });

    case "cancel":
      return updateItem(state, action.id, (item) => {
        if (item.status !== "queued" && item.status !== "uploading") return item;
        return { ...item, status: "canceled", error: undefined };
      });

    case "retry":
      return updateItem(state, action.id, (item) => {
        if (item.status !== "error" && item.status !== "canceled") return item;
        return { ...item, status: "queued", progress: 0, error: undefined };
      });

    case "dismiss":
      return state.filter((item) => item.id !== action.id);

    case "clearFinished":
      return state.filter((item) => item.status === "queued" || item.status === "uploading");

    default:
      return state;
  }
}

export function createUploadItem(
  file: File,
  parentFolderId: string | null,
  conflict: UploadConflictStrategy = "rename"
): UploadQueueItem {
  const id =
    typeof crypto !== "undefined" && "randomUUID" in crypto
      ? crypto.randomUUID()
      : `${Date.now()}-${Math.random().toString(16).slice(2)}`;

  return {
    id,
    file,
    name: file.name,
    size: file.size,
    parentFolderId,
    conflict,
    progress: 0,
    status: "queued",
  };
}
