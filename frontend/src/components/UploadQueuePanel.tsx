import { useState } from "react";
import type { UploadQueueItem } from "../hooks/uploadQueueReducer";
import styles from "./UploadQueuePanel.module.css";

function formatSize(bytes: number): string {
  if (bytes === 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"];
  const i = Math.floor(Math.log(bytes) / Math.log(1024));
  return `${(bytes / Math.pow(1024, i)).toFixed(i > 0 ? 1 : 0)} ${units[i]}`;
}

interface UploadQueuePanelProps {
  items: UploadQueueItem[];
  onCancel: (id: string) => void;
  onRetry: (id: string) => void;
  onDismiss: (id: string) => void;
  onClearFinished: () => void;
}

export default function UploadQueuePanel({
  items,
  onCancel,
  onRetry,
  onDismiss,
  onClearFinished,
}: UploadQueuePanelProps) {
  const [collapsed, setCollapsed] = useState(false);

  if (items.length === 0) return null;

  const activeCount = items.filter(
    (item) => item.status === "queued" || item.status === "uploading"
  ).length;
  const finishedCount = items.length - activeCount;

  return (
    <aside className={styles.panel} aria-label="Upload queue">
      <div className={styles.header}>
        <button className={styles.toggle} onClick={() => setCollapsed((value) => !value)}>
          <span className={styles.title}>Uploads</span>
          <span className={styles.count}>
            {activeCount > 0 ? `${activeCount} active` : `${finishedCount} finished`}
          </span>
        </button>
        <div className={styles.headerActions}>
          {finishedCount > 0 && (
            <button className={styles.textBtn} onClick={onClearFinished}>
              Clear
            </button>
          )}
          <button
            className={styles.textBtn}
            onClick={() => setCollapsed((value) => !value)}
            aria-label={collapsed ? "Expand upload queue" : "Collapse upload queue"}
          >
            {collapsed ? "Expand" : "Minimize"}
          </button>
        </div>
      </div>

      {!collapsed && (
        <div className={styles.list}>
          {items.map((item) => {
            const isActive = item.status === "queued" || item.status === "uploading";
            let statusText = "Queued";
            if (item.status === "uploading") statusText = `${item.progress}%`;
            if (item.status === "success") statusText = "Uploaded";
            if (item.status === "error") statusText = item.error || "Upload failed";
            if (item.status === "canceled") statusText = "Canceled";

            return (
              <div key={item.id} className={styles.item}>
                <div className={styles.itemTop}>
                  <span className={styles.name} title={item.name}>
                    {item.name}
                  </span>
                  <span className={styles.size}>{formatSize(item.size)}</span>
                </div>

                <div className={styles.progressTrack}>
                  <div
                    className={[
                      styles.progressFill,
                      item.status === "error" ? styles.progressError : "",
                      item.status === "canceled" ? styles.progressCanceled : "",
                      item.status === "success" ? styles.progressSuccess : "",
                    ]
                      .filter(Boolean)
                      .join(" ")}
                    style={{
                      width: `${item.status === "success" ? 100 : item.progress}%`,
                    }}
                  />
                </div>

                <div className={styles.itemBottom}>
                  <span
                    className={[
                      styles.status,
                      item.status === "error" ? styles.statusError : "",
                      item.status === "success" ? styles.statusSuccess : "",
                    ]
                      .filter(Boolean)
                      .join(" ")}
                    title={statusText}
                  >
                    {statusText}
                  </span>
                  <span className={styles.itemActions}>
                    {isActive && (
                      <button className={styles.actionBtn} onClick={() => onCancel(item.id)}>
                        Cancel
                      </button>
                    )}
                    {(item.status === "error" || item.status === "canceled") && (
                      <button className={styles.actionBtn} onClick={() => onRetry(item.id)}>
                        Retry
                      </button>
                    )}
                    {!isActive && (
                      <button
                        className={styles.actionBtn}
                        onClick={() => onDismiss(item.id)}
                        aria-label={`Dismiss ${item.name}`}
                      >
                        Dismiss
                      </button>
                    )}
                  </span>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </aside>
  );
}
