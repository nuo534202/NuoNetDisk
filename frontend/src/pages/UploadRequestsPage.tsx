import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Link, useSearchParams } from "react-router-dom";
import ListPagination from "../components/ListPagination";
import { usePagedList } from "../hooks/usePagedList";
import { folderService } from "../services/folders";
import { requestService } from "../services/requests";
import type { Folder, UploadRequest } from "../types";
import { errorMessage } from "../utils/errorMessage";
import { formatSize } from "../utils/fileTypes";
import styles from "./UploadRequestsPage.module.css";

const DAY_MS = 24 * 60 * 60 * 1000;

export default function UploadRequestsPage() {
  const [searchParams] = useSearchParams();
  const currentFolderId = searchParams.get("folder");
  const load = useCallback(
    (offset: number, limit: number) => requestService.list(offset, limit),
    [],
  );
  const list = usePagedList(load);
  const [folders, setFolders] = useState<Folder[]>([]);
  const [destination, setDestination] = useState(currentFolderId ?? "");
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [password, setPassword] = useState("");
  const [expiresInDays, setExpiresInDays] = useState("7");
  const [maxUses, setMaxUses] = useState("");
  const [maxSizeMB, setMaxSizeMB] = useState("");
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    folderService.list().then(
      (result) => {
        if (active) setFolders(result.items);
      },
      () => {
        if (active) setError("Could not load root folders");
      },
    );
    return () => {
      active = false;
    };
  }, []);

  async function createRequest(event: FormEvent) {
    event.preventDefault();
    setCreating(true);
    setError("");
    try {
      const days = Number(expiresInDays);
      if (!Number.isFinite(days) || days <= 0)
        throw {
          error: {
            code: "INVALID_INPUT",
            message: "Enter a positive number of days",
          },
        };
      const expiresAt = new Date(Date.now() + days * DAY_MS).toISOString();
      const uses = maxUses.trim() ? Number(maxUses) : null;
      if (uses !== null && (!Number.isFinite(uses) || uses <= 0))
        throw {
          error: {
            code: "INVALID_INPUT",
            message: "Enter a positive use limit",
          },
        };
      const maxFileSize = maxSizeMB.trim()
        ? Math.round(Number(maxSizeMB) * 1024 * 1024)
        : undefined;
      if (
        maxFileSize !== undefined &&
        (!Number.isFinite(maxFileSize) || maxFileSize <= 0)
      )
        throw {
          error: {
            code: "INVALID_INPUT",
            message: "Enter a positive file size",
          },
        };
      await requestService.create({
        title,
        description,
        password: password || undefined,
        destination_folder_id: destination || null,
        expires_at: expiresAt,
        max_uses: uses,
        max_file_size: maxFileSize,
      });
      setTitle("");
      setDescription("");
      setPassword("");
      setMaxUses("");
      setMaxSizeMB("");
      list.reloadFirst();
    } catch (requestError) {
      setError(errorMessage(requestError));
    } finally {
      setCreating(false);
    }
  }

  async function revoke(request: UploadRequest) {
    try {
      await requestService.revoke(request.id);
      if (list.page?.items.length === 1 && list.pageNumber > 1) list.previous();
      else list.reload();
    } catch (requestError) {
      setError(errorMessage(requestError));
    }
  }

  async function copyLink(request: UploadRequest) {
    try {
      await navigator.clipboard.writeText(
        requestService.pageUrl(request.token),
      );
    } catch {
      setError("Copy failed. Select the link and copy it manually.");
    }
  }

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <Link to="/" className={styles.back}>
          Back to files
        </Link>
        <h1>File requests</h1>
      </header>
      <main className={styles.content}>
        <form className={styles.form} onSubmit={createRequest}>
          <h2>New request</h2>
          <label>
            Title
            <input
              value={title}
              onChange={(event) => setTitle(event.target.value)}
              required
              maxLength={200}
            />
          </label>
          <label>
            Description
            <textarea
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              maxLength={1000}
              rows={3}
            />
          </label>
          <label>
            Destination
            <select
              value={destination}
              onChange={(event) => setDestination(event.target.value)}
            >
              <option value="">Root</option>
              {folders.map((folder) => (
                <option key={folder.id} value={folder.id}>
                  {folder.name}
                </option>
              ))}
              {currentFolderId &&
                !folders.some((folder) => folder.id === currentFolderId) && (
                  <option value={currentFolderId}>Current folder</option>
                )}
            </select>
          </label>
          <label>
            Optional password
            <input
              type="password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              maxLength={72}
              autoComplete="new-password"
            />
          </label>
          <div className={styles.fieldRow}>
            <label>
              Expires in days
              <input
                type="number"
                min="1"
                step="1"
                value={expiresInDays}
                onChange={(event) => setExpiresInDays(event.target.value)}
                required
              />
            </label>
            <label>
              Use limit
              <input
                type="number"
                min="1"
                step="1"
                value={maxUses}
                onChange={(event) => setMaxUses(event.target.value)}
                placeholder="Unlimited"
              />
            </label>
            <label>
              Max size (MB)
              <input
                type="number"
                min="1"
                step="1"
                value={maxSizeMB}
                onChange={(event) => setMaxSizeMB(event.target.value)}
                placeholder="Server limit"
              />
            </label>
          </div>
          {error && (
            <p className={styles.error} role="alert">
              {error}
            </p>
          )}
          <button type="submit" disabled={creating}>
            {creating ? "Creating..." : "Create request"}
          </button>
        </form>

        <section className={styles.listSection}>
          <h2>Active and past requests</h2>
          {list.loading && <p role="status">Loading...</p>}
          {list.page?.items.length === 0 && (
            <p className={styles.empty}>No file requests yet.</p>
          )}
          <ul className={styles.requestList}>
            {list.page?.items.map((request) => (
              <li key={request.id} className={styles.request}>
                <div className={styles.requestBody}>
                  <strong>{request.title}</strong>
                  <span>{request.description || "No description"}</span>
                  <span>
                    {request.is_revoked ? "Revoked" : "Active"} ·{" "}
                    {request.use_count}
                    {request.max_uses ? `/${request.max_uses}` : ""} uploads ·
                    up to {formatSize(request.max_file_size)}
                  </span>
                  <code>{requestService.pageUrl(request.token)}</code>
                </div>
                <div className={styles.requestActions}>
                  <button type="button" onClick={() => void copyLink(request)}>
                    Copy link
                  </button>
                  {!request.is_revoked && (
                    <button
                      type="button"
                      className={styles.danger}
                      onClick={() => void revoke(request)}
                    >
                      Revoke
                    </button>
                  )}
                </div>
              </li>
            ))}
          </ul>
          {list.page && (
            <ListPagination {...list} hasMore={list.page.has_more} />
          )}
        </section>
      </main>
    </div>
  );
}
