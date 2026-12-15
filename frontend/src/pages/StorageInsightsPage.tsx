import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import StorageUsage from "../components/StorageUsage";
import { insightsService } from "../services/insights";
import { useAuth } from "../store/useAuth";
import type { StorageInsights } from "../types";
import { errorMessage } from "../utils/errorMessage";
import { formatDate, formatSize } from "../utils/fileTypes";
import styles from "./StorageInsightsPage.module.css";

const CATEGORY_LABELS: Record<string, string> = {
  image: "Images",
  video: "Videos",
  audio: "Audio",
  document: "Documents",
  archive: "Archives",
  other: "Other",
};

function categoryLabel(category: string): string {
  return CATEGORY_LABELS[category] ?? "Other";
}

function folderLink(userHash: string, path: string): string {
  const encoded = path
    .split("/")
    .filter(Boolean)
    .map(encodeURIComponent)
    .join("/");
  return encoded ? `/${userHash}/${encoded}` : `/${userHash}`;
}

function previewLink(userHash: string, fileId: string): string {
  return `/${userHash}?preview=${fileId}`;
}

function percentage(part: number, total: number): number {
  if (total <= 0 || part <= 0) return 0;
  return Math.min(100, Math.max(1, Math.round((part / total) * 100)));
}

export default function StorageInsightsPage() {
  const { user } = useAuth();
  const userHash = user?.user_hash ?? "";
  const [insights, setInsights] = useState<StorageInsights | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [refreshKey, setRefreshKey] = useState(0);

  useEffect(() => {
    let active = true;
    insightsService.get().then(
      (result) => {
        if (!active) return;
        setInsights(result);
        setError("");
      },
      (failure) => {
        if (active) setError(errorMessage(failure, "Could not load storage insights."));
      },
    ).finally(() => {
      if (active) setLoading(false);
    });
    return () => {
      active = false;
    };
  }, [refreshKey]);

  function retry() {
    setLoading(true);
    setError("");
    setRefreshKey((current) => current + 1);
  }

  const reclaimableBytes = insights
    ? insights.duplicate_groups.reduce((sum, group) => sum + group.reclaimable_bytes, 0)
    : 0;

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <span className={styles.logo}>Storage insights</span>
        <Link to={`/${userHash}`} className={styles.backLink}>
          Back to files
        </Link>
      </header>

      <main className={styles.content}>
        {loading && <p className={styles.stateMessage} role="status">Loading storage insights...</p>}

        {!loading && error && !insights && (
          <div className={styles.errorState} role="alert">
            <p>{error}</p>
            <button type="button" className={styles.secondaryBtn} onClick={retry}>
              Try again
            </button>
          </div>
        )}

        {!loading && insights && (
          <>
            {error && <p className={styles.errorBanner} role="alert">{error}</p>}

            <section className={styles.overviewPanel} aria-labelledby="storage-overview-heading">
              <div className={styles.sectionHeader}>
                <div>
                  <h1 id="storage-overview-heading">Storage overview</h1>
                  <p>Usage across current files, versions, recycle bin, and pending cleanup.</p>
                </div>
                {reclaimableBytes > 0 && (
                  <span className={styles.savingsBadge}>
                    {formatSize(reclaimableBytes)} reclaimable
                  </span>
                )}
              </div>
              <div className={styles.usageCard}>
                <StorageUsage usage={insights.usage} />
              </div>
            </section>

            <div className={styles.twoColumn}>
              <section className={styles.panel} aria-labelledby="file-types-heading">
                <div className={styles.panelHeader}>
                  <h2 id="file-types-heading">By file type</h2>
                  <span className={styles.panelMeta}>
                    {insights.categories.reduce((sum, item) => sum + item.count, 0)} active files
                  </span>
                </div>
                {insights.categories.length === 0 ? (
                  <p className={styles.emptyState}>Upload files to see a storage breakdown.</p>
                ) : (
                  <ul className={styles.categoryList}>
                    {insights.categories.map((item) => {
                      const percent = percentage(item.bytes, insights.usage.active_bytes);
                      return (
                        <li key={item.category} className={styles.categoryItem}>
                          <div className={styles.rowTop}>
                            <span className={styles.rowTitle}>{categoryLabel(item.category)}</span>
                            <span className={styles.mono}>{formatSize(item.bytes)}</span>
                          </div>
                          <div className={styles.barTrack} aria-hidden="true">
                            <div className={styles.barFill} style={{ width: `${percent}%` }} />
                          </div>
                          <div className={styles.rowMeta}>
                            <span>{item.count} file{item.count === 1 ? "" : "s"}</span>
                            <span>{percent}%</span>
                          </div>
                        </li>
                      );
                    })}
                  </ul>
                )}
              </section>

              <section className={styles.panel} aria-labelledby="top-folders-heading">
                <div className={styles.panelHeader}>
                  <h2 id="top-folders-heading">Largest folders</h2>
                  <span className={styles.panelMeta}>Includes subfolders</span>
                </div>
                {insights.top_folders.length === 0 ? (
                  <p className={styles.emptyState}>No folders contain files yet.</p>
                ) : (
                  <ul className={styles.list}>
                    {insights.top_folders.map((folder) => (
                      <li key={folder.id} className={styles.listItem}>
                        <Link to={folderLink(userHash, folder.path || folder.name)} className={styles.itemName}>
                          {folder.path || folder.name}
                        </Link>
                        <span className={styles.mono}>{formatSize(folder.bytes)}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </section>
            </div>

            <section className={styles.panel} aria-labelledby="largest-files-heading">
              <div className={styles.panelHeader}>
                <h2 id="largest-files-heading">Largest files</h2>
                <span className={styles.panelMeta}>Top 10 by size</span>
              </div>
              {insights.top_files.length === 0 ? (
                <p className={styles.emptyState}>No active files yet.</p>
              ) : (
                <ul className={styles.list}>
                  {insights.top_files.map((file) => (
                    <li key={file.id} className={styles.listItem}>
                      <div className={styles.itemMain}>
                        <Link to={previewLink(userHash, file.id)} className={styles.itemName}>
                          {file.name}
                        </Link>
                        <span className={styles.itemSub}>
                          {file.parent_folder_id ? "In a folder" : "Root"} · {formatDate(file.updated_at)}
                        </span>
                      </div>
                      <span className={styles.mono}>{formatSize(file.size)}</span>
                    </li>
                  ))}
                </ul>
              )}
            </section>

            <section className={styles.panel} aria-labelledby="duplicates-heading">
              <div className={styles.panelHeader}>
                <div>
                  <h2 id="duplicates-heading">Duplicate files</h2>
                  <p className={styles.panelHint}>
                    Identical files stored more than once in your drive.
                  </p>
                </div>
                <span className={styles.panelMeta}>
                  {formatSize(reclaimableBytes)} reclaimable
                </span>
              </div>

              {insights.duplicate_groups.length === 0 ? (
                <p className={styles.emptyState}>No duplicate files found.</p>
              ) : (
                <div className={styles.duplicateGroups}>
                  {insights.duplicate_groups.map((group) => (
                    <article key={group.sha256_hash} className={styles.duplicateGroup}>
                      <header className={styles.duplicateHeader}>
                        <div>
                          <strong>{group.file_count} identical files</strong>
                          <span className={styles.itemSub}>
                            {formatSize(group.bytes_per_file)} each
                          </span>
                        </div>
                        <span className={styles.savingsText}>
                          {formatSize(group.reclaimable_bytes)} reclaimable
                        </span>
                      </header>
                      <ul className={styles.list}>
                        {group.files.map((file) => (
                          <li key={file.id} className={styles.listItem}>
                            <div className={styles.itemMain}>
                              <Link to={previewLink(userHash, file.id)} className={styles.itemName}>
                                {file.name}
                              </Link>
                              <span className={styles.itemSub}>{file.path}</span>
                            </div>
                            <span className={styles.mono}>{formatSize(file.size)}</span>
                          </li>
                        ))}
                      </ul>
                    </article>
                  ))}
                </div>
              )}
            </section>
          </>
        )}
      </main>
    </div>
  );
}
