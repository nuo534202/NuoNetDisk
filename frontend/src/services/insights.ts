import { api } from "./api";
import type { StorageInsights } from "../types";

export const insightsService = {
  get: () => api.get<StorageInsights>("/storage/insights"),
};
