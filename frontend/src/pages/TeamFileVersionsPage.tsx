import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from "react";
import { Link, useParams } from "react-router-dom";
import ListPagination from "../components/ListPagination";
import { usePagedList } from "../hooks/usePagedList";
import { teamService } from "../services/team";
import { errorMessage } from "../utils/errorMessage";
import { formatSize } from "../utils/fileTypes";
import styles from "./TeamPages.module.css";

export default function TeamFileVersionsPage() {
  const { spaceId = "", fileId = "" } = useParams();
  const load = useCallback(
    (offset: number, limit: number) =>
      teamService.versions(spaceId, fileId, offset, limit),
    [spaceId, fileId],
  );
  const list = usePagedList(load);
  const [fileName, setFileName] = useState("");
  const [selected, setSelected] = useState<File | null>(null);
  const [progress, setProgress] = useState<number | null>(null);
  const [restoring, setRestoring] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const abortUpload = useRef<(() => void) | null>(null);

  useEffect(() => {
    let active = true;
    teamService.getFile(spaceId, fileId).then(
      (file) => {
        if (active) setFileName(file.name);
      },
      (failure) => {
        if (active) setError(errorMessage(failure));
      },
    );
    return () => {
      active = false;
    };
  }, [spaceId, fileId]);

  useEffect(() => () => abortUpload.current?.(), []);

  async function upload(event: FormEvent) {
    event.preventDefault();
    if (!selected) return;
    setError("");
    setNotice("");
    setProgress(0);
    const transfer = teamService.uploadVersion(
      spaceId,
      fileId,
      selected,
      (loaded, total) => {
        if (total) setProgress(Math.round((100 * loaded) / total));
      },
    );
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
    if (
      !window.confirm(
        `Restore version ${number}? The current content will stay in version history.`,
      )
    )
      return;
    setRestoring(true);
    setError("");
    setNotice("");
    try {
      await teamService.restoreVersion(spaceId, fileId, number);
      setNotice(`Version ${number} is now current.`);
      list.reloadFirst();
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setRestoring(false);
    }
  }

  const busy = restoring || progress !== null;

  return (
    <main className={styles.page}>
      <header className={styles.header}>
        <div>
          <p className={styles.eyebrow}>Team file</p>
          <h1>Version history</h1>
        </div>
        <Link to={`/team-spaces/${spaceId}`} className={styles.back}>
          Back to space
        </Link>
      </header>

      <section className={styles.panel}>
        {fileName && <p className={styles.meta}>{fileName}</p>}
        {list.loading && <p role="status">Loading...</p>}
        {(error || list.error) && (
          <p className={styles.error} role="alert">
            {error || list.error}
          </p>
        )}
        {notice && <p role="status">{notice}</p>}

        <form onSubmit={upload}>
          <label>
            Choose a new version
            <input
              ref={input}
              type="file"
              disabled={busy}
              onChange={(event) => setSelected(event.target.files?.[0] ?? null)}
            />
          </label>
          <button type="submit" disabled={!selected || busy}>
            Upload version
          </button>
          {progress !== null && (
            <>
              <progress
                className={styles.progress}
                value={progress}
                max="100"
              />
              <button type="button" onClick={() => abortUpload.current?.()}>
                Cancel upload
              </button>
            </>
          )}
        </form>

        <ul className={styles.rowList}>
          {list.page?.items.map((version) => (
            <li key={version.number} className={styles.row}>
              <div>
                <strong>
                  Version {version.number}
                  {version.is_current ? " · Current" : ""}
                </strong>
                <span className={styles.meta}>
                  {formatSize(version.size)} ·{" "}
                  {new Date(version.created_at).toLocaleString()}
                </span>
              </div>
              <div className={styles.rowActions}>
                <a
                  href={teamService.downloadVersionUrl(
                    spaceId,
                    fileId,
                    version.number,
                  )}
                >
                  Download
                </a>
                {!version.is_current && (
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => void restore(version.number)}
                  >
                    Restore
                  </button>
                )}
              </div>
            </li>
          ))}
        </ul>
        {list.page && <ListPagination {...list} hasMore={list.page.has_more} />}
      </section>
    </main>
  );
}
