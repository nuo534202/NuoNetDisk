import { useCallback, useState } from "react";
import { Link } from "react-router-dom";
import ListPagination from "../components/ListPagination";
import { usePagedList } from "../hooks/usePagedList";
import { fileService } from "../services/files";
import { useAuth } from "../store/useAuth";
import type { File as AppFile, MediaType } from "../types";
import { formatDate, formatSize } from "../utils/fileTypes";
import styles from "./MediaLibraryPage.module.css";

const MEDIA_TYPES: Array<{ value: MediaType | ""; label: string }> = [
  { value: "", label: "All media" },
  { value: "image", label: "Images" },
  { value: "video", label: "Videos" },
  { value: "audio", label: "Audio" },
];

export default function MediaLibraryPage() {
  const [type, setType] = useState<MediaType | "">("");

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <Link to="/" className={styles.back}>
          Back to files
        </Link>
        <h1>Media library</h1>
      </header>
      <div className={styles.tabs} role="tablist" aria-label="Media type">
        {MEDIA_TYPES.map((item) => (
          <button
            key={item.value || "all"}
            type="button"
            role="tab"
            aria-selected={type === item.value}
            className={type === item.value ? styles.activeTab : styles.tab}
            onClick={() => setType(item.value)}
          >
            {item.label}
          </button>
        ))}
      </div>
      <MediaList key={type || "all"} type={type} />
    </div>
  );
}

function MediaList({ type }: { type: MediaType | "" }) {
  const { user } = useAuth();
  const userHash = user?.user_hash ?? "";
  const load = useCallback(
    (offset: number, limit: number) =>
      fileService.media(type || undefined, offset, limit),
    [type],
  );
  const list = usePagedList(load);

  return (
    <main className={styles.content}>
      {list.loading && <p role="status">Loading...</p>}
      {list.error && (
        <p className={styles.error} role="alert">
          {list.error}
        </p>
      )}
      {!list.loading && list.page?.items.length === 0 && (
        <p className={styles.empty}>
          Upload an image, video, or audio file to see it here.
        </p>
      )}
      <div className={styles.grid}>
        {list.page?.items.map((file) => (
          <MediaCard key={file.id} file={file} userHash={userHash} />
        ))}
      </div>
      {list.page && <ListPagination {...list} hasMore={list.page.has_more} />}
    </main>
  );
}

function MediaCard({ file, userHash }: { file: AppFile; userHash: string }) {
  const previewUrl = fileService.previewUrl(file.id);
  return (
    <article className={styles.card}>
      <div className={styles.preview}>
        {file.mime_type.startsWith("image/") ? (
          <img src={previewUrl} alt={file.name} loading="lazy" />
        ) : file.mime_type.startsWith("video/") ? (
          <video controls preload="metadata" src={previewUrl} />
        ) : (
          <audio controls preload="metadata" src={previewUrl} />
        )}
      </div>
      <div className={styles.cardBody}>
        <Link className={styles.name} to={`/${userHash}?preview=${file.id}`}>
          {file.name}
        </Link>
        <span className={styles.meta}>
          {formatSize(file.size)} · {formatDate(file.updated_at)}
        </span>
      </div>
    </article>
  );
}
