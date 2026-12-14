import { api, apiUrl } from "./api";
import type {
  ShareLink,
  SharedResourceResponse,
  UnlockShareResponse,
} from "../types";

function tokenPath(token: string): string {
  return `/shares/token/${encodeURIComponent(token)}`;
}

function withAccess(path: string, access?: string | null): string {
  if (!access) return path;
  const separator = path.includes("?") ? "&" : "?";
  return `${path}${separator}access=${encodeURIComponent(access)}`;
}

export const shareService = {
  list: () => api.get<{ items: ShareLink[]; total: number }>("/shares"),

  create: (data: {
    resource_type: "file" | "folder";
    resource_id: string;
    permission: "read" | "write";
    expires_at?: string | null;
    password?: string;
    max_downloads?: number | null;
  }) => api.post<ShareLink>("/shares", data),

  revoke: (shareId: string) => api.del<void>(`/shares/${shareId}`),

  access: (token: string, access?: string | null, folderId?: string | null) => {
    const params = new URLSearchParams();
    if (access) params.set("access", access);
    if (folderId) params.set("folder_id", folderId);
    const qs = params.toString();
    return api.publicGet<SharedResourceResponse>(
      `${tokenPath(token)}${qs ? `?${qs}` : ""}`,
    );
  },

  unlock: (token: string, password: string) =>
    api.publicPost<UnlockShareResponse>(`${tokenPath(token)}/unlock`, {
      password,
    }),

  fileDownloadUrl: (token: string, fileId: string, access?: string | null) =>
    withAccess(apiUrl(`${tokenPath(token)}/files/${fileId}/download`), access),

  filePreviewUrl: (token: string, fileId: string, access?: string | null) =>
    withAccess(apiUrl(`${tokenPath(token)}/files/${fileId}/preview`), access),

  archiveUrl: (
    token: string,
    access?: string | null,
    folderId?: string | null,
  ) => {
    const params = new URLSearchParams();
    if (access) params.set("access", access);
    if (folderId) params.set("folder_id", folderId);
    const query = params.toString();
    return `${apiUrl(`${tokenPath(token)}/archive`)}${query ? `?${query}` : ""}`;
  },

  pageUrl: (token: string) => `${window.location.origin}/s/${token}`,
};
