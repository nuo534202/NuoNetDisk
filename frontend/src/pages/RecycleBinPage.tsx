import { useState, useEffect } from "react";
import { Link } from "react-router-dom";
import { useAuth } from "../store/useAuth";
import { recycleBinService } from "../services/recycleBin";
import { SvgIcon } from "../components/icons";
import { ICON_PATHS } from "../components/iconPaths";
import { getExtension, getFileType } from "../utils/fileTypes";
import type { File, Folder } from "../types";
import styles from "./RecycleBinPage.module.css";

function formatDateTime(dateStr: string): string {
  const d = new Date(dateStr);
  return d.toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function formatExpiration(expiresAt: string): string {
  const now = Date.now();
  const expiry = new Date(expiresAt).getTime();
  const diffMs = expiry - now;
  if (diffMs <= 0) return "Expired";
  const totalHours = Math.floor(diffMs / (60 * 60 * 1000));
  const days = Math.floor(totalHours / 24);
  const hours = totalHours % 24;
  if (days > 0) return `${days}d ${hours}h remaining`;
  return `${totalHours}h remaining`;
}


type Tab = "files" | "folders";

export default function RecycleBinPage() {
  const { user } = useAuth();
  const [tab, setTab] = useState<Tab>("files");
  const [files, setFiles] = useState<File[]>([]);
  const [folders, setFolders] = useState<Folder[]>([]);

  useEffect(() => {
    if (tab === "files") {
      recycleBinService.listFiles({ limit: 100 })
        .then((res) => setFiles(res.items))
        .catch(() => setFiles([]));
    } else {
      recycleBinService.listFolders({ limit: 100 })
        .then((res) => setFolders(res.items))
        .catch(() => setFolders([]));
    }
  }, [tab]);

  function reloadFiles() {
    recycleBinService.listFiles({ limit: 100 })
      .then((res) => setFiles(res.items))
      .catch(() => setFiles([]));
  }

  function reloadFolders() {
    recycleBinService.listFolders({ limit: 100 })
      .then((res) => setFolders(res.items))
      .catch(() => setFolders([]));
  }

  async function handleRestoreFile(fileId: string) {
    await recycleBinService.restoreFile(fileId);
    reloadFiles();
  }

  async function handlePermanentDeleteFile(fileId: string) {
    await recycleBinService.permanentDeleteFile(fileId);
    reloadFiles();
  }

  async function handleRestoreFolder(folderId: string) {
    await recycleBinService.restoreFolder(folderId);
    reloadFolders();
  }

  async function handlePermanentDeleteFolder(folderId: string) {
    await recycleBinService.permanentDeleteFolder(folderId);
    reloadFolders();
  }

  const displayItems = tab === "files" ? files : folders;

  return (
    <div className={styles.container}>
      <header className={styles.header}>
        <span className={styles.logo}>Recycle Bin</span>
        <div className={styles.headerActions}>
          <Link to={`/${user?.user_hash}`} className={styles.linkBtn}>Back to files</Link>
        </div>
      </header>

      <div className={styles.tabs}>
        <button
          className={`${styles.tab} ${tab === "files" ? styles.tabActive : ""}`}
          onClick={() => setTab("files")}
        >
          Files
        </button>
        <button
          className={`${styles.tab} ${tab === "folders" ? styles.tabActive : ""}`}
          onClick={() => setTab("folders")}
        >
          Folders
        </button>
      </div>

      <div className={styles.content}>
        {displayItems.length === 0 ? (
          <div className={styles.empty}>
            <div className={styles.emptyIcon}>&#128466;</div>
            <p>No deleted {tab} found</p>
          </div>
        ) : (
          <div className={styles.gridTable}>
            <div className={styles.gridHeader}>
              <span></span>
              <span>Name</span>
              <span>Deleted at</span>
              <span>Expires in</span>
              <span>Actions</span>
            </div>

            {displayItems.map((item) => {
              const isFile = "size" in item;
              const f = item as File;
              const folder = item as Folder;

              return (
                <div key={item.id} className={styles.gridRow}>
                  <span className={styles.rowIcon}>
                    {isFile
                      ? <SvgIcon path={ICON_PATHS[getFileType(getExtension(item.name)) as keyof typeof ICON_PATHS] || ICON_PATHS.generic} />
                      : <SvgIcon path={ICON_PATHS.folder} />}
                  </span>
                  <span className={styles.rowName}>{item.name}</span>
                  <span className={styles.rowDate}>
                    {item.deleted_at ? formatDateTime(item.deleted_at) : "-"}
                  </span>
                  <span className={styles.rowExpiry}>
                    {item.expires_at ? formatExpiration(item.expires_at) : "-"}
                  </span>
                  <span className={styles.rowActions}>
                    <button
                      className={`${styles.actionBtn} ${styles.restoreBtn}`}
                      onClick={() => isFile ? handleRestoreFile(f.id) : handleRestoreFolder(folder.id)}
                      title="Restore"
                    >
                      <SvgIcon path={ICON_PATHS.restore} />
                    </button>
                    <button
                      className={`${styles.actionBtn} ${styles.deleteBtn}`}
                      onClick={() => isFile ? handlePermanentDeleteFile(f.id) : handlePermanentDeleteFolder(folder.id)}
                      title="Delete permanently"
                    >
                      <SvgIcon path={ICON_PATHS.delete} />
                    </button>
                  </span>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
