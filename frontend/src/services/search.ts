import { api } from "./api";
import type { SearchResponse } from "../types";

export interface SearchParams {
  q?: string;
  type?: "all" | "file" | "folder";
  category?: "image" | "video" | "audio" | "document" | "archive" | "other" | "";
  tag_id?: string;
  size_min?: number;
  size_max?: number;
  updated_after?: string;
  updated_before?: string;
  sort?: "name" | "size" | "created_at" | "updated_at";
  order?: "asc" | "desc";
  offset?: number;
  limit?: number;
}

export function buildSearchQuery(params: SearchParams): string {
  const query = new URLSearchParams();

  if (params.q) query.set("q", params.q);
  if (params.type && params.type !== "all") query.set("type", params.type);
  if (params.category) query.set("category", params.category);
  if (params.tag_id) query.set("tag_id", params.tag_id);
  if (params.size_min !== undefined) query.set("size_min", String(params.size_min));
  if (params.size_max !== undefined) query.set("size_max", String(params.size_max));
  if (params.updated_after) query.set("updated_after", params.updated_after);
  if (params.updated_before) query.set("updated_before", params.updated_before);
  if (params.sort) query.set("sort", params.sort);
  if (params.order) query.set("order", params.order);
  if (params.offset !== undefined) query.set("offset", String(params.offset));
  if (params.limit !== undefined) query.set("limit", String(params.limit));

  return query.toString();
}

export const searchService = {
  search: (params: SearchParams) => {
    const qs = buildSearchQuery(params);
    return api.get<SearchResponse>(`/search${qs ? `?${qs}` : ""}`);
  },
};
