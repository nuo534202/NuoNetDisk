import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Link, useParams } from "react-router-dom";
import ListPagination from "../components/ListPagination";
import styles from "../components/DrivePage.module.css";
import { usePagedList } from "../hooks/usePagedList";
import { fileService } from "../services/files";
import { folderService } from "../services/folders";
import { useAuth } from "../store/useAuth";
import { errorMessage } from "../utils/errorMessage";
import { formatSize } from "../utils/fileTypes";

export default function FileVersionsPage() {
  const { fileId = "" } = useParams();
  const { user } = useAuth();
  const home = `/${user?.user_hash ?? ""}`;
  const load = useCallback((offset: number, limit: number) => fileService.versions(fileId, offset, limit), [fileId]);
  const list = usePagedList(load);
  const [fileInfo, setFileInfo] = useState<{ name: string; back: string }>();
  const [selected, setSelected] = useState<File | null>(null);
  const [progress, setProgress] = useState<number | null>(null);
  const [restoring, setRestoring] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const abortUpload = useRef<(() => void) | null>(null);

  useEffect(() => {
    let active = true;
    fileService.get(fileId).then(async file => {
      let back = home;
      if (file.parent_folder_id) {
        const ancestors = await folderService.getAncestors(file.parent_folder_id).catch(() => []);
        const path = ancestors.map(folder => encodeURIComponent(folder.name)).join("/");
        if (path) back = `${home}/${path}`;
      }
      if (active) setFileInfo({ name: file.name, back });
    }).catch(() => {
      if (active) setFileInfo(undefined);
    });
    return () => { active = false; };
  }, [fileId, home]);

  useEffect(() => () => abortUpload.current?.(), []);

  async function upload(event: FormEvent) {
    event.preventDefault();
    if (!selected) return;
    setError("");
    setNotice("");
    setProgress(0);
    const transfer = fileService.uploadVersion(fileId, selected, (loaded, total) => {
      if (total) setProgress(Math.round(100 * loaded / total));
    });
    abortUpload.current = transfer.abort;
    try {
      const version = await transfer.promise;
      setSelected(null);
      if (input.current) input.current.value = "";
      setNotice(`Version ${version.number} is now current.`);
      list.reloadFirst();
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setProgress(null);
      abortUpload.current = null;
    }
  }

  async function restore(number: number) {
    if (!window.confirm(`Restore version ${number}? The current content will stay in version history.`)) return;
    setRestoring(true);
    setError("");
    setNotice("");
    try {
      await fileService.restoreVersion(fileId, number);
      setNotice(`Version ${number} is now current.`);
      list.reloadFirst();
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setRestoring(false);
    }
  }

  async function download(number: number) {
    setError("");
    try {
      await fileService.get(fileId);
      window.location.assign(fileService.downloadVersionUrl(fileId, number));
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  const busy = restoring || progress !== null;

  return (
    <div className={styles.page}>
      <header className={styles.header}><Link to={fileInfo?.back ?? home}>Back to files</Link></header>
      <main className={styles.content}>
        <h1>Version history</h1>
        {fileInfo && <p className={styles.rowTitle}>{fileInfo.name}</p>}
        {list.loading && <p role="status">Loading…</p>}
        {(error || list.error) && <p className={styles.error} role="alert">{error || list.error}</p>}
        {notice && <p className={styles.notice} role="status">{notice}</p>}
        {list.page && (
          <>
            <form className={styles.form} onSubmit={upload}>
              <label className={styles.field}>
                Choose a new version
                <input ref={input} type="file" disabled={busy} onChange={event => setSelected(event.target.files?.[0] ?? null)} />
              </label>
              <div className={styles.actions}>
                <button className={styles.primary} type="submit" disabled={!selected || busy}>Upload version</button>
                {progress !== null && (
                  <>
                    <span role="status">{progress === 100 ? "Saving…" : `${progress}% uploaded`}</span>
                    <button type="button" onClick={() => abortUpload.current?.()}>Cancel upload</button>
                  </>
                )}
              </div>
            </form>
            <ul className={styles.rowList}>
              {list.page.items.map(version => (
                <li key={version.number} className={styles.row}>
                  <div>
                    <strong>Version {version.number}{version.is_current ? " · Current" : ""}</strong>
                    <span className={styles.meta}>{formatSize(version.size)} · {new Date(version.created_at).toLocaleString()}</span>
                  </div>
                  <div className={styles.actions}>
                    <button type="button" onClick={() => void download(version.number)}
                      aria-label={`Download version ${version.number}`}>Download</button>
                    {!version.is_current && (
                      <button type="button" disabled={busy} onClick={() => void restore(version.number)}
                        aria-label={`Restore version ${version.number}`}>Restore</button>
                    )}
                  </div>
                </li>
              ))}
            </ul>
            <ListPagination {...list} hasMore={list.page.has_more} />
          </>
        )}
      </main>
    </div>
  );
}
