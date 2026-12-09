import type { StorageUsage as Usage } from "../types";
import { formatSize } from "../utils/fileTypes";
import styles from "./DrivePage.module.css";

export default function StorageUsage({ usage }: { usage: Usage }) {
  const quota = usage.quota_bytes;
  const categories = [
    ["Current files", usage.active_bytes],
    ["Version history", usage.history_bytes],
    ["Recycle bin", usage.trash_bytes],
    ["Uploads and pending cleanup", usage.pending_bytes],
  ] as const;

  return (
    <>
      <p>
        <strong>{formatSize(usage.used_bytes)} used</strong>
        {" / "}{quota === null ? "Unlimited" : formatSize(quota)}
      </p>
      {quota !== null && quota > 0 && (
        <progress className={styles.meter} value={Math.min(usage.used_bytes, quota)} max={quota} aria-label="Storage used" />
      )}
      <dl className={styles.usage}>
        {categories.map(([name, size]) => (
          <div key={name}><dt>{name}</dt><dd>{formatSize(size)}</dd></div>
        ))}
      </dl>
    </>
  );
}
