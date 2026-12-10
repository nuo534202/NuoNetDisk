import {
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
  type FormEvent,
} from "react";
import { useParams } from "react-router-dom";
import { requestService } from "../services/requests";
import type { File as AppFile, PublicUploadRequest } from "../types";
import { errorMessage } from "../utils/errorMessage";
import { formatSize } from "../utils/fileTypes";
import styles from "./PublicRequestPage.module.css";

export default function PublicRequestPage() {
  const { token = "" } = useParams();
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [request, setRequest] = useState<PublicUploadRequest | null>(null);
  const [requestExhausted, setRequestExhausted] = useState(false);
  const [password, setPassword] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [loading, setLoading] = useState(true);
  const [uploading, setUploading] = useState(false);
  const [progress, setProgress] = useState(0);
  const [uploaded, setUploaded] = useState<AppFile | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    requestService
      .publicGet(token)
      .then(
        (result) => {
          if (active) setRequest(result);
        },
        (requestError) => {
          if (active)
            setError(
              errorMessage(requestError, "This request is not available."),
            );
        },
      )
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [token]);

  function selectFile(event: ChangeEvent<HTMLInputElement>) {
    const selected = event.target.files?.[0] ?? null;
    setFile(selected);
    setUploaded(null);
    setError("");
    if (selected && request && selected.size > request.max_file_size) {
      setError(
        `This request accepts files up to ${formatSize(request.max_file_size)}.`,
      );
    }
  }

  async function upload(event: FormEvent) {
    event.preventDefault();
    if (!file) {
      setError("Choose a file to upload.");
      return;
    }
    if (request && file.size > request.max_file_size) {
      setError(
        `This request accepts files up to ${formatSize(request.max_file_size)}.`,
      );
      return;
    }
    setUploading(true);
    setError("");
    setProgress(0);
    try {
      const result = await requestService.publicUpload(
        token,
        file,
        password,
        (loaded, total) => {
          setProgress(total ? Math.round((loaded / total) * 100) : 0);
        },
      );
      setUploaded(result);
      setFile(null);
      if (fileInputRef.current) fileInputRef.current.value = "";
      try {
        setRequest(await requestService.publicGet(token));
      } catch {
        // The final permitted upload makes the capability unavailable.
        setRequest(null);
        setRequestExhausted(true);
      }
    } catch (requestError) {
      setError(errorMessage(requestError, "Upload failed. Please try again."));
    } finally {
      setUploading(false);
    }
  }

  if (loading)
    return (
      <main className={styles.page}>
        <p role="status">Loading...</p>
      </main>
    );

  return (
    <main className={styles.page}>
      <div className={styles.card}>
        <span className={styles.badge}>File request</span>
        <h1>
          {requestExhausted
            ? "Request complete"
            : (request?.title ?? "Unavailable request")}
        </h1>
        {requestExhausted && <p>This request has reached its upload limit.</p>}
        {request?.description && <p>{request.description}</p>}
        {request && (
          <p className={styles.meta}>
            Maximum size: {formatSize(request.max_file_size)}
            {request.remaining_uses !== null &&
              ` · ${request.remaining_uses} upload${request.remaining_uses === 1 ? "" : "s"} remaining`}
          </p>
        )}
        {error && (
          <p className={styles.error} role="alert">
            {error}
          </p>
        )}
        {request && (
          <form onSubmit={upload}>
            {request.requires_password && (
              <label>
                Request password
                <input
                  type="password"
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  required
                  maxLength={72}
                  autoComplete="current-password"
                />
              </label>
            )}
            <label className={styles.fileLabel}>
              Choose file
              <input
                ref={fileInputRef}
                type="file"
                onChange={selectFile}
                required={!uploaded}
              />
            </label>
            {file && (
              <p className={styles.fileName}>
                {file.name} · {formatSize(file.size)}
              </p>
            )}
            <button type="submit" disabled={uploading || !file}>
              {uploading ? `Uploading ${progress}%` : "Upload file"}
            </button>
            {uploading && (
              <progress
                className={styles.progress}
                value={progress}
                max="100"
                aria-label="Upload progress"
              />
            )}
          </form>
        )}
        {uploaded && (
          <p className={styles.success} role="status">
            Uploaded “{uploaded.name}” successfully. Thank you!
          </p>
        )}
      </div>
    </main>
  );
}
