import type { SmartFilter } from "../types";
import type { SmartFilterInput } from "../services/smartFilters";

export type SearchTypeFilter = "all" | "file" | "folder";
export type SearchCategoryFilter =
  | ""
  | "image"
  | "video"
  | "audio"
  | "document"
  | "archive"
  | "other";
export type SearchSortValue =
  | "name:asc"
  | "name:desc"
  | "updated_at:desc"
  | "updated_at:asc"
  | "size:desc"
  | "size:asc"
  | "created_at:desc"
  | "created_at:asc";

export interface SearchFilterState {
  type: SearchTypeFilter;
  category: SearchCategoryFilter;
  sizeMin: number | null;
  sizeMax: number | null;
  updatedWithinDays: number | null;
  sort: SearchSortValue;
  tagId: string;
}

export const DEFAULT_SEARCH_FILTERS: SearchFilterState = {
  type: "all",
  category: "",
  sizeMin: null,
  sizeMax: null,
  updatedWithinDays: null,
  sort: "name:asc",
  tagId: "",
};

export const SIZE_PRESETS = {
  small: { min: 0, max: 1024 * 1024 - 1 },
  medium: { min: 1024 * 1024, max: 100 * 1024 * 1024 },
  large: { min: 100 * 1024 * 1024 + 1, max: null },
} as const;

const SORTS = new Set(["name", "size", "created_at", "updated_at"]);
const CATEGORIES = new Set(["", "image", "video", "audio", "document", "archive", "other"]);

export function splitSortValue(value: SearchSortValue): {
  sort: NonNullable<SmartFilterInput["sort"]>;
  order: "asc" | "desc";
} {
  const [sort, order] = value.split(":");
  return {
    sort: SORTS.has(sort) ? (sort as NonNullable<SmartFilterInput["sort"]>) : "name",
    order: order === "desc" ? "desc" : "asc",
  };
}

export function makeSortValue(
  sort: SmartFilterInput["sort"],
  order: SmartFilterInput["order"],
): SearchSortValue {
  const normalizedSort = typeof sort === "string" && SORTS.has(sort) ? sort : "name";
  const normalizedOrder = order === "desc" ? "desc" : "asc";
  return `${normalizedSort}:${normalizedOrder}` as SearchSortValue;
}

export function buildSmartFilterInput(
  name: string,
  query: string,
  filters: SearchFilterState,
): SmartFilterInput {
  const { sort, order } = splitSortValue(filters.sort);
  return {
    name: name.trim(),
    q: query.trim() || undefined,
    type: filters.type,
    category: filters.category || undefined,
    size_min: filters.sizeMin,
    size_max: filters.sizeMax,
    updated_within_days: filters.updatedWithinDays,
    sort,
    order,
    tag_id: filters.tagId || null,
  };
}

export function applySmartFilter(filter: SmartFilter): {
  query: string;
  filters: SearchFilterState;
} {
  return {
    query: filter.q,
    filters: {
      type: filter.type,
      category: CATEGORIES.has(filter.category)
        ? (filter.category as SearchCategoryFilter)
        : "",
      sizeMin: filter.size_min,
      sizeMax: filter.size_max,
      updatedWithinDays: filter.updated_within_days,
      sort: makeSortValue(filter.sort, filter.order),
      tagId: filter.tag_id ?? "",
    },
  };
}

export function sizePresetKey(
  sizeMin: number | null,
  sizeMax: number | null,
): "" | "small" | "medium" | "large" | "custom" {
  if (sizeMin === null && sizeMax === null) return "";
  if (sizeMin === SIZE_PRESETS.small.min && sizeMax === SIZE_PRESETS.small.max) return "small";
  if (sizeMin === SIZE_PRESETS.medium.min && sizeMax === SIZE_PRESETS.medium.max) return "medium";
  if (sizeMin === SIZE_PRESETS.large.min && sizeMax === null) return "large";
  return "custom";
}
