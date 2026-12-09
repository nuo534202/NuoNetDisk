import { useState } from "react";
import { Link } from "react-router-dom";
import ListPagination from "../components/ListPagination";
import styles from "../components/DrivePage.module.css";
import { usePagedList } from "../hooks/usePagedList";
import { driveService } from "../services/drive";
import { useAuth } from "../store/useAuth";
import type { DriveShortcut } from "../types";
import { errorMessage } from "../utils/errorMessage";
import { shortcutPath } from "../utils/drivePath";

export default function DriveShortcutsPage({ recent }: { recent: boolean }) {
  const { user } = useAuth();
  const userHash = user?.user_hash ?? "";
  const list = usePagedList(recent ? driveService.recent : driveService.favorites);
  const [removing, setRemoving] = useState(false);
  const [actionError, setActionError] = useState("");

  async function remove(item: DriveShortcut) {
    setRemoving(true);
    setActionError("");
    try {
      await driveService.setFavorite(item.resource_type, item.id, false);
      if (list.page?.items.length === 1 && list.pageNumber > 1) list.previous();
      else list.reload();
    } catch (error) {
      setActionError(errorMessage(error));
    } finally {
      setRemoving(false);
    }
  }

  return (
    <div className={styles.page}>
      <header className={styles.header}><Link to={`/${userHash}`}>Back to files</Link></header>
      <main className={styles.content}>
        <h1>{recent ? "Recent files" : "Favorites"}</h1>
        {list.loading && <p role="status">Loading…</p>}
        {(list.error || actionError) && <p className={styles.error} role="alert">{list.error || actionError}</p>}
        {list.page?.items.length === 0 && (
          <p className={styles.meta}>{recent ? "Uploaded, downloaded, and previewed files appear here." : "Star a file or folder to find it here."}</p>
        )}
        {!!list.page?.items.length && (
          <ul className={styles.rowList}>
            {list.page.items.map(item => (
              <li key={`${item.resource_type}:${item.id}`} className={styles.row}>
                <div className={styles.rowTitle}>
                  <Link to={shortcutPath(userHash, item)}>{item.name}</Link>
                  <span className={styles.meta}>{item.resource_type === "folder" ? "Folder" : "File"} · {item.location || "Root"}</span>
                </div>
                {recent ? (
                  <time className={styles.meta} dateTime={item.recorded_at}>{new Date(item.recorded_at).toLocaleString()}</time>
                ) : (
                  <button type="button" disabled={removing} onClick={() => void remove(item)}>Remove favorite</button>
                )}
              </li>
            ))}
          </ul>
        )}
        {list.page && <ListPagination {...list} hasMore={list.page.has_more} />}
      </main>
    </div>
  );
}
