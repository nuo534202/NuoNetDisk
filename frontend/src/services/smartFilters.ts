import { api } from "./api";
import type { SmartFilter } from "../types";

export interface SmartFilterInput {
  name: string;
  q?: string;
  type?: "all" | "file" | "folder";
  category?: string;
  size_min?: number | null;
  size_max?: number | null;
  updated_within_days?: number | null;
  sort?: "name" | "size" | "created_at" | "updated_at";
  order?: "asc" | "desc";
  tag_id?: string | null;
}

export const smartFilterService = {
  list: () => api.get<{ items: SmartFilter[] }>("/smart-filters"),
  create: (input: SmartFilterInput) => api.post<SmartFilter>("/smart-filters", input),
  update: (filterId: string, input: SmartFilterInput) =>
    api.patch<SmartFilter>(`/smart-filters/${filterId}`, input),
  delete: (filterId: string) => api.del<void>(`/smart-filters/${filterId}`),
};
