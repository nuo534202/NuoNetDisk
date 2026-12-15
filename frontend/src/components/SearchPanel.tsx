import { useEffect, useRef, useState, type FormEvent } from "react";
import { searchService } from "../services/search";
import { smartFilterService } from "../services/smartFilters";
import { tagService } from "../services/tags";
import type { SearchResultItem, SmartFilter, Tag } from "../types";
import { errorMessage } from "../utils/errorMessage";
import { formatSize, getExtension, getFileType } from "../utils/fileTypes";
import {
  applySmartFilter,
  buildSmartFilterInput,
  DEFAULT_SEARCH_FILTERS,
  SIZE_PRESETS,
  sizePresetKey,
  splitSortValue,
  type SearchCategoryFilter,
  type SearchFilterState,
  type SearchSortValue,
  type SearchTypeFilter,
} from "../utils/searchFilters";
import { SvgIcon } from "./icons";
import { ICON_PATHS } from "./iconPaths";
import styles from "./SearchPanel.module.css";

interface SearchPanelProps {
  query: string;
  onQueryChange: (query: string) => void;
  onClose: () => void;
  onOpenFolder: (item: SearchResultItem) => void;
  onOpenFile: (item: SearchResultItem) => void;
}

const PAGE_SIZE = 50;
const DATE_PRESETS = [7, 30, 365];
const SORT_OPTIONS: Array<{ value: SearchSortValue; label: string }> = [
  { value: "name:asc", label: "Name A–Z" },
  { value: "name:desc", label: "Name Z–A" },
  { value: "updated_at:desc", label: "Newest modified" },
  { value: "updated_at:asc", label: "Oldest modified" },
  { value: "size:desc", label: "Largest first" },
  { value: "size:asc", label: "Smallest first" },
  { value: "created_at:desc", label: "Newest created" },
  { value: "created_at:asc", label: "Oldest created" },
];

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

function customSizeLabel(sizeMin: number | null, sizeMax: number | null): string {
  const lower = sizeMin === null ? "0 B" : formatSize(sizeMin);
  const upper = sizeMax === null ? "any size" : formatSize(sizeMax);
  return `Custom (${lower} – ${upper})`;
}

export default function SearchPanel({
  query,
  onQueryChange,
  onClose,
  onOpenFolder,
  onOpenFile,
}: SearchPanelProps) {
  const [filters, setFilters] = useState<SearchFilterState>({ ...DEFAULT_SEARCH_FILTERS });
  const [tags, setTags] = useState<Tag[]>([]);
  const [savedFilters, setSavedFilters] = useState<SmartFilter[]>([]);
  const [selectedFilterId, setSelectedFilterId] = useState("");
  const [filterName, setFilterName] = useState("");
  const [savingFilter, setSavingFilter] = useState(false);
  const [deletingFilter, setDeletingFilter] = useState(false);
  const [metaError, setMetaError] = useState("");
  const [metaMessage, setMetaMessage] = useState("");

  const [results, setResults] = useState<SearchResultItem[]>([]);
  const [total, setTotal] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const requestId = useRef(0);
  const trimmedQuery = query.trim();
  const hasFilters =
    filters.type !== "all" ||
    filters.category !== "" ||
    filters.sizeMin !== null ||
    filters.sizeMax !== null ||
    filters.updatedWithinDays !== null ||
    filters.tagId !== "";
  const active = trimmedQuery !== "" || hasFilters;
  const sizePreset = sizePresetKey(filters.sizeMin, filters.sizeMax);
  const dateValue = filters.updatedWithinDays === null ? "" : String(filters.updatedWithinDays);
  const hasCustomDate = filters.updatedWithinDays !== null && !DATE_PRESETS.includes(filters.updatedWithinDays);

  useEffect(() => {
    let activeRequest = true;
    Promise.all([tagService.list(), smartFilterService.list()]).then(
      ([tagResponse, filterResponse]) => {
        if (!activeRequest) return;
        setTags(tagResponse.items);
        setSavedFilters(filterResponse.items);
      },
      (failure) => {
        if (activeRequest) {
          setMetaError(errorMessage(failure, "Saved filters and tags are unavailable right now."));
        }
      },
    );
    return () => {
      activeRequest = false;
    };
  }, []);

  function buildParams(offset: number) {
    const { sort, order } = splitSortValue(filters.sort);
    const params: Parameters<typeof searchService.search>[0] = {
      q: trimmedQuery || undefined,
      type: filters.type,
      category: filters.category,
      tag_id: filters.tagId || undefined,
      sort,
      order,
      offset,
      limit: PAGE_SIZE,
    };

    if (filters.sizeMin !== null) params.size_min = filters.sizeMin;
    if (filters.sizeMax !== null) params.size_max = filters.sizeMax;

    if (filters.updatedWithinDays !== null) {
      const after = new Date(Date.now() - filters.updatedWithinDays * 24 * 60 * 60 * 1000);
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
  }, [
    trimmedQuery,
    filters.type,
    filters.category,
    filters.sizeMin,
    filters.sizeMax,
    filters.updatedWithinDays,
    filters.sort,
    filters.tagId,
    active,
  ]);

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

  function changeFilters(patch: Partial<SearchFilterState>) {
    setFilters((current) => ({ ...current, ...patch }));
    setMetaMessage("");
  }

  function handleSizeChange(value: string) {
    if (value === "") {
      changeFilters({ sizeMin: null, sizeMax: null });
      return;
    }
    if (value === "custom") return;
    const preset = SIZE_PRESETS[value as keyof typeof SIZE_PRESETS];
    if (preset) {
      changeFilters({ sizeMin: preset.min, sizeMax: preset.max });
    }
  }

  function clearFilters() {
    setFilters({ ...DEFAULT_SEARCH_FILTERS });
    setSelectedFilterId("");
    setMetaError("");
    setMetaMessage("");
  }

  function handleSelectSavedFilter(value: string) {
    setSelectedFilterId(value);
    setMetaError("");
    if (!value) {
      setMetaMessage("");
      return;
    }
    const saved = savedFilters.find((item) => item.id === value);
    if (!saved) return;
    const applied = applySmartFilter(saved);
    onQueryChange(applied.query);
    setFilters(applied.filters);
    setMetaMessage(`Applied ${saved.name}.`);
  }

  async function saveCurrentFilter(event: FormEvent) {
    event.preventDefault();
    const name = filterName.trim();
    if (!name || !active) return;
    setSavingFilter(true);
    setMetaError("");
    setMetaMessage("");
    try {
      const created = await smartFilterService.create(buildSmartFilterInput(name, trimmedQuery, filters));
      setSavedFilters((current) =>
        [...current, created].sort((a, b) => a.name.localeCompare(b.name)),
      );
      setSelectedFilterId(created.id);
      setFilterName("");
      setMetaMessage(`Saved ${created.name}.`);
    } catch (failure) {
      setMetaError(errorMessage(failure, "Could not save this smart filter."));
    } finally {
      setSavingFilter(false);
    }
  }

  async function deleteSelectedFilter() {
    const target = savedFilters.find((item) => item.id === selectedFilterId);
    if (!target) return;
    if (!window.confirm(`Delete smart filter "${target.name}"?`)) return;
    setDeletingFilter(true);
    setMetaError("");
    setMetaMessage("");
    try {
      await smartFilterService.delete(target.id);
      setSavedFilters((current) => current.filter((item) => item.id !== target.id));
      setSelectedFilterId("");
      setMetaMessage(`Deleted ${target.name}.`);
    } catch (failure) {
      setMetaError(errorMessage(failure, "Could not delete this smart filter."));
    } finally {
      setDeletingFilter(false);
    }
  }

  return (
    <div className={styles.panel} role="dialog" aria-label="Global search results">
      <div className={styles.filters}>
        <select
          className={styles.select}
          value={filters.type}
          onChange={(event) => changeFilters({ type: event.target.value as SearchTypeFilter })}
          aria-label="Filter by item type"
        >
          <option value="all">All types</option>
          <option value="file">Files</option>
          <option value="folder">Folders</option>
        </select>

        <select
          className={styles.select}
          value={filters.category}
          onChange={(event) =>
            changeFilters({ category: event.target.value as SearchCategoryFilter })
          }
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
          value={filters.tagId}
          onChange={(event) => changeFilters({ tagId: event.target.value })}
          aria-label="Filter by tag"
        >
          <option value="">All tags</option>
          {filters.tagId && !tags.some((tag) => tag.id === filters.tagId) && (
            <option value={filters.tagId}>Selected tag</option>
          )}
          {tags.map((tag) => (
            <option key={tag.id} value={tag.id}>
              {tag.name}
            </option>
          ))}
        </select>

        <select
          className={styles.select}
          value={sizePreset}
          onChange={(event) => handleSizeChange(event.target.value)}
          aria-label="Filter by size"
        >
          <option value="">Any size</option>
          <option value="small">Under 1 MB</option>
          <option value="medium">1 – 100 MB</option>
          <option value="large">Over 100 MB</option>
          {sizePreset === "custom" && (
            <option value="custom">{customSizeLabel(filters.sizeMin, filters.sizeMax)}</option>
          )}
        </select>

        <select
          className={styles.select}
          value={dateValue}
          onChange={(event) =>
            changeFilters({
              updatedWithinDays: event.target.value ? Number(event.target.value) : null,
            })
          }
          aria-label="Filter by modified date"
        >
          <option value="">Any time</option>
          {hasCustomDate && (
            <option value={dateValue}>Last {filters.updatedWithinDays} days</option>
          )}
          <option value="7">Last 7 days</option>
          <option value="30">Last 30 days</option>
          <option value="365">Last year</option>
        </select>

        <select
          className={styles.select}
          value={filters.sort}
          onChange={(event) => changeFilters({ sort: event.target.value as SearchSortValue })}
          aria-label="Sort results"
        >
          {SORT_OPTIONS.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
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

      <div className={styles.savedBar}>
        <div className={styles.savedPicker}>
          <select
            className={styles.select}
            value={selectedFilterId}
            onChange={(event) => handleSelectSavedFilter(event.target.value)}
            aria-label="Saved smart filters"
          >
            <option value="">Saved filters</option>
            {savedFilters.map((item) => (
              <option key={item.id} value={item.id}>
                {item.name}
              </option>
            ))}
          </select>
          {selectedFilterId && (
            <button
              type="button"
              className={styles.secondaryBtn}
              onClick={() => void deleteSelectedFilter()}
              disabled={deletingFilter}
            >
              {deletingFilter ? "Deleting…" : "Delete"}
            </button>
          )}
        </div>

        <form className={styles.saveForm} onSubmit={saveCurrentFilter}>
          <input
            className={styles.nameInput}
            value={filterName}
            onChange={(event) => setFilterName(event.target.value)}
            placeholder="Name current filters"
            aria-label="Smart filter name"
            maxLength={100}
          />
          <button
            type="submit"
            className={styles.saveBtn}
            disabled={!filterName.trim() || !active || savingFilter}
            title={!active ? "Search or choose a filter before saving." : undefined}
          >
            {savingFilter ? "Saving…" : "Save filter"}
          </button>
        </form>
      </div>

      {metaError && (
        <p className={styles.metaError} role="alert">
          {metaError}
        </p>
      )}
      {metaMessage && !metaError && (
        <p className={styles.metaMessage} role="status">
          {metaMessage}
        </p>
      )}

      <div className={styles.results}>
        {!active && (
          <div className={styles.placeholder}>
            <p>Start typing to search across your drive.</p>
            <p className={styles.placeholderHint}>
              You can also filter by type, category, tag, size, date, and sort order.
            </p>
          </div>
        )}

        {active && loading && results.length === 0 && (
          <div className={styles.placeholder}>Searching…</div>
        )}

        {active && !loading && error && <div className={styles.placeholder}>{error}</div>}

        {active && !loading && !error && results.length === 0 && (
          <div className={styles.placeholder}>
            No matches for <strong>{trimmedQuery || "the selected filters"}</strong>.
          </div>
        )}

        {active &&
          results.map((item) => (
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
              {item.size !== null && (
                <span className={styles.resultSize}>{formatSize(item.size)}</span>
              )}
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
