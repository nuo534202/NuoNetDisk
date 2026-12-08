import { useEffect, useRef, useState } from "react";
import { searchService } from "../services/search";
import type { SearchResultItem } from "../types";
import { SvgIcon } from "./icons";
import { ICON_PATHS } from "./iconPaths";
import { formatSize, getExtension, getFileType } from "../utils/fileTypes";
import styles from "./SearchPanel.module.css";

type TypeFilter = "all" | "file" | "folder";
type CategoryFilter = "" | "image" | "video" | "audio" | "document" | "archive" | "other";
type SizeFilter = "" | "small" | "medium" | "large";
type DateFilter = "" | "7d" | "30d" | "365d";
type SortFilter = "name" | "updated" | "size";

interface SearchPanelProps {
  query: string;
  onClose: () => void;
  onOpenFolder: (item: SearchResultItem) => void;
  onOpenFile: (item: SearchResultItem) => void;
}

const PAGE_SIZE = 50;

function highlight(text: string, query: string) {
  const needle = query.trim();
  if (!needle) return text;
  const index = text.toLowerCase().indexOf(needle.toLowerCase());
  if (index === -1) return text;
  return (
    <>
      {text.slice(0, index)}
      <mark>{text.slice(index, index + needle.length)}</mark>
      {text.slice(index + needle.length)}
    </>
  );
}

function iconFor(item: SearchResultItem): string {
  if (item.type === "folder") return ICON_PATHS.folder;
  return ICON_PATHS[getFileType(getExtension(item.name)) as keyof typeof ICON_PATHS] || ICON_PATHS.generic;
}

export default function SearchPanel({
  query,
  onClose,
  onOpenFolder,
  onOpenFile,
}: SearchPanelProps) {
  const [type, setType] = useState<TypeFilter>("all");
  const [category, setCategory] = useState<CategoryFilter>("");
  const [sizeFilter, setSizeFilter] = useState<SizeFilter>("");
  const [dateFilter, setDateFilter] = useState<DateFilter>("");
  const [sortFilter, setSortFilter] = useState<SortFilter>("name");

  const [results, setResults] = useState<SearchResultItem[]>([]);
  const [total, setTotal] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const requestId = useRef(0);
  const trimmedQuery = query.trim();
  const hasFilters = type !== "all" || category !== "" || sizeFilter !== "" || dateFilter !== "";
  const active = trimmedQuery !== "" || hasFilters;

  function buildParams(offset: number) {
    const params: Parameters<typeof searchService.search>[0] = {
      q: trimmedQuery || undefined,
      type,
      category,
      sort: sortFilter === "updated" ? "updated_at" : sortFilter,
      order: sortFilter === "name" ? "asc" : "desc",
      offset,
      limit: PAGE_SIZE,
    };

    if (sizeFilter === "small") {
      params.size_min = 0;
      params.size_max = 1024 * 1024 - 1;
    } else if (sizeFilter === "medium") {
      params.size_min = 1024 * 1024;
      params.size_max = 100 * 1024 * 1024;
    } else if (sizeFilter === "large") {
      params.size_min = 100 * 1024 * 1024 + 1;
    }

    if (dateFilter) {
      const days = dateFilter === "7d" ? 7 : dateFilter === "30d" ? 30 : 365;
      const after = new Date(Date.now() - days * 24 * 60 * 60 * 1000);
      params.updated_after = after.toISOString();
    }

    return params;
  }

  useEffect(() => {
    const id = ++requestId.current;
    if (!active) return;

    const timer = window.setTimeout(() => {
      setLoading(true);
      setError(null);
      searchService
        .search(buildParams(0))
        .then((response) => {
          if (requestId.current !== id) return;
          setResults(response.items);
          setTotal(response.total);
          setHasMore(response.has_more);
        })
        .catch(() => {
          if (requestId.current !== id) return;
          setResults([]);
          setTotal(0);
          setHasMore(false);
          setError("Search is unavailable right now.");
        })
        .finally(() => {
          if (requestId.current === id) setLoading(false);
        });
    }, 250);

    return () => window.clearTimeout(timer);
    // buildParams is derived from these primitive values.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [trimmedQuery, type, category, sizeFilter, dateFilter, sortFilter, active]);

  async function loadMore() {
    const id = ++requestId.current;
    setLoadingMore(true);
    try {
      const response = await searchService.search(buildParams(results.length));
      if (requestId.current !== id) return;
      setResults((current) => [...current, ...response.items]);
      setTotal(response.total);
      setHasMore(response.has_more);
    } catch {
      if (requestId.current === id) setError("Could not load more results.");
    } finally {
      if (requestId.current === id) setLoadingMore(false);
    }
  }

  function clearFilters() {
    setType("all");
    setCategory("");
    setSizeFilter("");
    setDateFilter("");
    setSortFilter("name");
  }

  return (
    <div className={styles.panel} role="dialog" aria-label="Global search results">
      <div className={styles.filters}>
        <select
          className={styles.select}
          value={type}
          onChange={(event) => setType(event.target.value as TypeFilter)}
          aria-label="Filter by item type"
        >
          <option value="all">All types</option>
          <option value="file">Files</option>
          <option value="folder">Folders</option>
        </select>

        <select
          className={styles.select}
          value={category}
          onChange={(event) => setCategory(event.target.value as CategoryFilter)}
          aria-label="Filter by file category"
        >
          <option value="">All categories</option>
          <option value="image">Images</option>
          <option value="video">Videos</option>
          <option value="audio">Audio</option>
          <option value="document">Documents</option>
          <option value="archive">Archives</option>
          <option value="other">Other</option>
        </select>

        <select
          className={styles.select}
          value={sizeFilter}
          onChange={(event) => setSizeFilter(event.target.value as SizeFilter)}
          aria-label="Filter by size"
        >
          <option value="">Any size</option>
          <option value="small">Under 1 MB</option>
          <option value="medium">1 – 100 MB</option>
          <option value="large">Over 100 MB</option>
        </select>

        <select
          className={styles.select}
          value={dateFilter}
          onChange={(event) => setDateFilter(event.target.value as DateFilter)}
          aria-label="Filter by modified date"
        >
          <option value="">Any time</option>
          <option value="7d">Last 7 days</option>
          <option value="30d">Last 30 days</option>
          <option value="365d">Last year</option>
        </select>

        <select
          className={styles.select}
          value={sortFilter}
          onChange={(event) => setSortFilter(event.target.value as SortFilter)}
          aria-label="Sort results"
        >
          <option value="name">Name A–Z</option>
          <option value="updated">Newest first</option>
          <option value="size">Largest first</option>
        </select>

        {hasFilters && (
          <button className={styles.clearBtn} onClick={clearFilters}>
            Clear filters
          </button>
        )}

        <button className={styles.closeBtn} onClick={onClose} aria-label="Close search">
          <SvgIcon path={ICON_PATHS.close} size={16} />
        </button>
      </div>

      <div className={styles.results}>
        {!active && (
          <div className={styles.placeholder}>
            <p>Start typing to search across your drive.</p>
            <p className={styles.placeholderHint}>You can also filter by type, category, size, and date.</p>
          </div>
        )}

        {active && loading && results.length === 0 && <div className={styles.placeholder}>Searching…</div>}

        {active && !loading && error && <div className={styles.placeholder}>{error}</div>}

        {active && !loading && !error && results.length === 0 && (
          <div className={styles.placeholder}>
            No matches for <strong>{trimmedQuery || "the selected filters"}</strong>.
          </div>
        )}

        {results.map((item) => (
          <button
            key={`${item.type}-${item.id}`}
            className={styles.result}
            onClick={() => {
              if (item.type === "folder") {
                onOpenFolder(item);
              } else {
                onOpenFile(item);
              }
            }}
          >
            <span className={styles.resultIcon}>
              <SvgIcon path={iconFor(item)} />
            </span>
            <span className={styles.resultMain}>
              <span className={styles.resultName}>{highlight(item.name, trimmedQuery)}</span>
              <span className={styles.resultMeta}>
                {item.location} · {item.type === "folder" ? "Folder" : "File"}
              </span>
            </span>
            {item.size !== null && <span className={styles.resultSize}>{formatSize(item.size)}</span>}
          </button>
        ))}

        {active && !loading && results.length > 0 && (
          <div className={styles.footer}>
            <span className={styles.footerText}>
              {total} result{total === 1 ? "" : "s"}
            </span>
            {hasMore && (
              <button className={styles.moreBtn} onClick={loadMore} disabled={loadingMore}>
                {loadingMore ? "Loading…" : "Load more"}
              </button>
            )}
          </div>
        )}
      </div>

    </div>
  );
}
