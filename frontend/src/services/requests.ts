import { api, uploadFileWithProgress } from "./api";
import { pageQuery } from "./drive";
import type {
  File as AppFile,
  PaginatedResponse,
  PublicUploadRequest,
  UploadRequest,
} from "../types";

export interface CreateUploadRequestInput {
  title: string;
  description?: string;
  password?: string;
  destination_folder_id?: string | null;
  expires_at?: string;
  max_uses?: number | null;
  max_file_size?: number;
}

export const requestService = {
  list: (offset: number, limit: number) =>
    api.get<PaginatedResponse<UploadRequest>>(
      `/requests?${pageQuery(offset, limit)}`,
    ),

  create: (input: CreateUploadRequestInput) =>
    api.post<UploadRequest>("/requests", input),

  revoke: (requestId: string) => api.del<void>(`/requests/${requestId}`),

  publicGet: (token: string) =>
    api.publicGet<PublicUploadRequest>(`/requests/token/${token}`),

  publicUpload: (
    token: string,
    file: File,
    password: string,
    onProgress?: (loaded: number, total: number) => void,
  ) => {
    const headers: Record<string, string> = {};
    if (password) headers["X-Request-Password"] = password;
    const query = new URLSearchParams({ name: file.name });
    return uploadFileWithProgress<AppFile>(
      `/requests/token/${token}?${query}`,
      file,
      onProgress,
      { headers, skipAuth: true },
    ).promise;
  },

  pageUrl: (token: string) => `${window.location.origin}/r/${token}`,
};
