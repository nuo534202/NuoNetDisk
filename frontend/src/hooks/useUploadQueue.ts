import { useCallback, useEffect, useReducer, useRef } from "react";
import { fileService, type UploadConflictStrategy } from "../services/files";
import type { ErrorResponse } from "../types";
import {
  createUploadItem,
  uploadQueueReducer,
  type UploadQueueItem,
} from "./uploadQueueReducer";

const MAX_CONCURRENT_UPLOADS = 2;

function uploadErrorMessage(err: unknown): string {
  if (err && typeof err === "object" && "error" in err) {
    const body = err as ErrorResponse;
    if (body.error?.message) return body.error.message;
  }
  if (err instanceof Error) return err.message;
  return "Upload failed";
}

export function useUploadQueue(onUploaded?: () => void) {
  const [items, dispatch] = useReducer(uploadQueueReducer, []);
  const activeIds = useRef(new Set<string>());
  const aborters = useRef(new Map<string, () => void>());
  const onUploadedRef = useRef(onUploaded);

  useEffect(() => {
    onUploadedRef.current = onUploaded;
  }, [onUploaded]);

  const startUpload = useCallback((item: UploadQueueItem) => {
    if (activeIds.current.has(item.id)) return;
    activeIds.current.add(item.id);
    dispatch({ type: "start", id: item.id });

    const handle = fileService.uploadWithProgress(
      item.file,
      item.parentFolderId,
      (loaded, total) => dispatch({ type: "progress", id: item.id, loaded, total }),
      item.conflict
    );
    aborters.current.set(item.id, handle.abort);

    handle.promise
      .then(() => {
        dispatch({ type: "success", id: item.id });
        onUploadedRef.current?.();
      })
      .catch((err) => {
        dispatch({ type: "failed", id: item.id, message: uploadErrorMessage(err) });
      })
      .finally(() => {
        activeIds.current.delete(item.id);
        aborters.current.delete(item.id);
      });
  }, []);

  useEffect(() => {
    const uploading = items.filter((item) => item.status === "uploading").length;
    const slots = MAX_CONCURRENT_UPLOADS - uploading;
    if (slots <= 0) return;

    const queued = items.filter((item) => item.status === "queued").slice(0, slots);
    for (const item of queued) {
      startUpload(item);
    }
  }, [items, startUpload]);

  const enqueue = useCallback((
    files: File[],
    parentFolderId: string | null,
    conflict: UploadConflictStrategy = "rename"
  ) => {
    if (files.length === 0) return;
    dispatch({
      type: "enqueue",
      items: files.map((file) => createUploadItem(file, parentFolderId, conflict)),
    });
  }, []);

  const enqueueTargets = useCallback((
    targets: Array<{ file: File; parentFolderId: string | null }>,
    conflict: UploadConflictStrategy = "rename"
  ) => {
    if (targets.length === 0) return;
    dispatch({
      type: "enqueue",
      items: targets.map((target) => createUploadItem(target.file, target.parentFolderId, conflict)),
    });
  }, []);

  const cancel = useCallback((id: string) => {
    aborters.current.get(id)?.();
    dispatch({ type: "cancel", id });
  }, []);

  const retry = useCallback((id: string) => {
    dispatch({ type: "retry", id });
  }, []);

  const dismiss = useCallback((id: string) => {
    aborters.current.get(id)?.();
    dispatch({ type: "dismiss", id });
  }, []);

  const clearFinished = useCallback(() => {
    dispatch({ type: "clearFinished" });
  }, []);

  return { items, enqueue, enqueueTargets, cancel, retry, dismiss, clearFinished };
}
