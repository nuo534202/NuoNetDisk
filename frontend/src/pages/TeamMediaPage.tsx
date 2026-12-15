import { useCallback, useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import ListPagination from "../components/ListPagination";
import { usePagedList } from "../hooks/usePagedList";
import { teamService } from "../services/team";
import type { MediaType, TeamSpace } from "../types";
import { formatDate, formatSize } from "../utils/fileTypes";
import styles from "./TeamPages.module.css";

const MEDIA_TYPES: Array<{ value: MediaType | ""; label: string }> = [
  { value: "", label: "All media" },
  { value: "image", label: "Images" },
  { value: "video", label: "Videos" },
  { value: "audio", label: "Audio" },
];

export default function TeamMediaPage() {
  const { spaceId = "" } = useParams();
  const [space, setSpace] = useState<TeamSpace | null>(null);
  const [type, setType] = useState<MediaType | "">("");

  useEffect(() => {
    let active = true;
    teamService.getSpace(spaceId).then(
      result => { if (active) setSpace(result); },
      () => undefined,
    );
    return () => { active = false; };
  }, [spaceId]);

  return (
    <main className={styles.page}>
      <header className={styles.header}>
        <div>
          <p className={styles.eyebrow}>{space?.name ?? "Team space"}</p>
          <h1>Team media</h1>
        </div>
        <div className={styles.headerActions}>
          <Link to={`/team-spaces/${spaceId}`} className={styles.back}>Back to space</Link>
        </div>
      </header>

      <div className={styles.tabs} role="tablist" aria-label="Team media type">
        {MEDIA_TYPES.map(item => (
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

      <TeamMediaList key={type || "all"} spaceId={spaceId} type={type} />
    </main>
  );
}

function TeamMediaList({ spaceId, type }: { spaceId: string; type: MediaType | "" }) {
  const load = useCallback(
    (offset: number, limit: number) => teamService.media(spaceId, type || undefined, offset, limit),
    [spaceId, type],
  );
  const list = usePagedList(load);

  return (
    <section className={styles.section}>
      {list.loading && <p role="status">Loading...</p>}
      {list.error && <p className={styles.error} role="alert">{list.error}</p>}
      {list.page?.items.length === 0 && <p className={styles.empty}>No team media found.</p>}
      <div className={styles.mediaGrid}>
        {list.page?.items.map(file => (
          <article key={file.id} className={styles.mediaCard}>
            <div className={styles.mediaPreview}>
              {file.mime_type.startsWith("image/") ? (
                <img src={teamService.previewUrl(spaceId, file.id)} alt={file.name} loading="lazy" />
              ) : file.mime_type.startsWith("video/") ? (
                <video controls preload="metadata" src={teamService.previewUrl(spaceId, file.id)} />
              ) : (
                <audio controls preload="metadata" src={teamService.previewUrl(spaceId, file.id)} />
              )}
            </div>
            <div className={styles.cardBody}>
              <strong>{file.name}</strong>
              <span>{formatSize(file.size)} · {formatDate(file.updated_at)}</span>
              <a href={teamService.downloadUrl(spaceId, file.id)}>Download</a>
            </div>
          </article>
        ))}
      </div>
      {list.page && <ListPagination {...list} hasMore={list.page.has_more} />}
    </section>
  );
}
