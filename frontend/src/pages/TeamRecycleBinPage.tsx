import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { teamService } from "../services/team";
import { useAuth } from "../store/useAuth";
import type { File as AppFile, TeamFolder, TeamSpace } from "../types";
import { errorMessage } from "../utils/errorMessage";
import { formatSize } from "../utils/fileTypes";
import styles from "./TeamPages.module.css";

function formatDateTime(value: string | null): string {
  if (!value) return "-";
  return new Date(value).toLocaleString();
}

function formatExpiration(value: string | null): string {
  if (!value) return "-";
  const milliseconds = new Date(value).getTime() - Date.now();
  if (milliseconds <= 0) return "Expiring soon";
  const hours = Math.ceil(milliseconds / (60 * 60 * 1000));
  if (hours <= 48) return `${hours} hours`;
  return `${Math.ceil(hours / 24)} days`;
}

export default function TeamRecycleBinPage() {
  const { spaceId = "" } = useParams();
  const { user } = useAuth();
  const [space, setSpace] = useState<TeamSpace | null>(null);
  const [tab, setTab] = useState<"files" | "folders">("files");
  const [files, setFiles] = useState<AppFile[]>([]);
  const [folders, setFolders] = useState<TeamFolder[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    let active = true;
    teamService.getSpace(spaceId).then(result => { if (active) setSpace(result); });
    return () => { active = false; };
  }, [spaceId]);

  useEffect(() => {
    let active = true;
    if (tab === "files") {
      teamService.recycleFiles(spaceId).then(
        result => { if (active) setFiles(result.items); },
        failure => { if (active) setError(errorMessage(failure)); }
      );
    } else {
      teamService.recycleFolders(spaceId).then(
        result => { if (active) setFolders(result.items); },
        failure => { if (active) setError(errorMessage(failure)); }
      );
    }
    return () => { active = false; };
  }, [spaceId, tab]);

  function reload() {
    if (tab === "files") {
      teamService.recycleFiles(spaceId).then(result => setFiles(result.items));
    } else {
      teamService.recycleFolders(spaceId).then(result => setFolders(result.items));
    }
  }

  async function restoreFile(item: AppFile) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await teamService.restoreRecycleFile(spaceId, item.id);
      setNotice(`Restored "${item.name}".`);
      reload();
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setBusy(false);
    }
  }

  async function restoreFolder(item: TeamFolder) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await teamService.restoreRecycleFolder(spaceId, item.id);
      setNotice(`Restored "${item.name}".`);
      reload();
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setBusy(false);
    }
  }

  async function purge(item: AppFile | TeamFolder, kind: "file" | "folder") {
    if (!window.confirm(`Permanently delete "${item.name}" and all stored versions?`)) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const result = kind === "file"
        ? await teamService.purgeRecycleFile(spaceId, item.id)
        : await teamService.purgeRecycleFolder(spaceId, item.id);
      if (result?.pending) {
        setNotice("Object cleanup is queued. Storage use will update after cleanup.");
      } else {
        setNotice(`Permanently deleted "${item.name}".`);
      }
      reload();
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setBusy(false);
    }
  }

  const canRestore = space?.role === "owner" || space?.role === "editor";
  const canPurge = space?.role === "owner" && user?.is_admin === false;
  const displayItems = tab === "files" ? files : folders;

  return (
    <main className={styles.page}>
      <header className={styles.header}>
        <div>
          <p className={styles.eyebrow}>{space?.name ?? "Team space"}</p>
          <h1>Team recycle bin</h1>
        </div>
        <div className={styles.headerActions}>
          <Link to={`/team-spaces/${spaceId}`} className={styles.back}>Back to space</Link>
        </div>
      </header>

      <div className={styles.tabs} role="tablist" aria-label="Deleted team items">
        <button type="button" role="tab" aria-selected={tab === "files"} className={tab === "files" ? styles.activeTab : styles.tab} onClick={() => setTab("files")}>
          Files
        </button>
        <button type="button" role="tab" aria-selected={tab === "folders"} className={tab === "folders" ? styles.activeTab : styles.tab} onClick={() => setTab("folders")}>
          Folders
        </button>
      </div>

      <section className={styles.section}>
        {error && <p className={styles.error} role="alert">{error}</p>}
        {notice && <p role="status">{notice}</p>}
        {displayItems.length === 0 && <p className={styles.empty}>No deleted team {tab} found.</p>}
        <ul className={styles.rowList}>
          {tab === "files"
            ? files.map(item => (
              <li key={item.id} className={styles.row}>
                <div>
                  <strong>{item.name}</strong>
                  <span className={styles.meta}>
                    {formatSize(item.size)} · deleted {formatDateTime(item.deleted_at)} · expires in {formatExpiration(item.expires_at)}
                  </span>
                </div>
                <div className={styles.rowActions}>
                  {canRestore && <button type="button" disabled={busy} onClick={() => void restoreFile(item)}>Restore</button>}
                  {canPurge && <button type="button" className={styles.danger} disabled={busy} onClick={() => void purge(item, "file")}>Delete permanently</button>}
                </div>
              </li>
            ))
            : folders.map(item => (
              <li key={item.id} className={styles.row}>
                <div>
                  <strong>{item.name}</strong>
                  <span className={styles.meta}>
                    Folder · deleted {formatDateTime(item.deleted_at)} · expires in {formatExpiration(item.expires_at)}
                  </span>
                </div>
                <div className={styles.rowActions}>
                  {canRestore && <button type="button" disabled={busy} onClick={() => void restoreFolder(item)}>Restore</button>}
                  {canPurge && <button type="button" className={styles.danger} disabled={busy} onClick={() => void purge(item, "folder")}>Delete permanently</button>}
                </div>
              </li>
            ))}
        </ul>
      </section>
    </main>
  );
}
