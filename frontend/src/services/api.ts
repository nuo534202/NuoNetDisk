import type { ErrorResponse } from "../types";

const BASE_URL = import.meta.env.VITE_API_BASE_URL || "http://localhost:8080/api/v1";

let accessToken: string | null = null;
let refreshToken: string | null = null;
let onUnauthorized: (() => void) | null = null;

export function setAuthTokens(access: string, refresh: string) {
  accessToken = access;
  refreshToken = refresh;
}

export function clearAuthTokens() {
  accessToken = null;
  refreshToken = null;
}

export function getAccessToken(): string | null {
  return accessToken;
}

export function setOnUnauthorized(handler: () => void) {
  onUnauthorized = handler;
}

export async function refreshAccessToken(): Promise<boolean> {
  if (!refreshToken) return false;

  try {
    const response = await fetch(`${BASE_URL}/auth/refresh`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ refresh_token: refreshToken }),
    });

    if (!response.ok) return false;

    const data = await response.json();
    setAuthTokens(data.access_token, data.refresh_token);
    return true;
  } catch {
    return false;
  }
}

async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  options?: { skipAuth?: boolean; rawResponse?: boolean }
): Promise<T> {
  const url = `${BASE_URL}${path}`;
  const headers: Record<string, string> = {};
  const isFormData = body instanceof FormData;

  if (!options?.rawResponse && !isFormData) {
    headers["Content-Type"] = "application/json";
  }

  if (!options?.skipAuth && accessToken) {
    headers["Authorization"] = `Bearer ${accessToken}`;
  }

  const fetchOptions: RequestInit = {
    method,
    headers,
  };

  if (body && !options?.rawResponse && !isFormData) {
    fetchOptions.body = JSON.stringify(body);
  }

  if (body && (options?.rawResponse || isFormData)) {
    fetchOptions.body = body as BodyInit;
  }

  let response = await fetch(url, fetchOptions);

  if (response.status === 401 && !options?.skipAuth && refreshToken) {
    const refreshed = await refreshAccessToken();
    if (refreshed) {
      headers["Authorization"] = `Bearer ${accessToken}`;
      response = await fetch(url, fetchOptions);
    } else {
      clearAuthTokens();
      onUnauthorized?.();
      throw new Error("Session expired");
    }
  }

  if (options?.rawResponse) {
    return response as unknown as T;
  }

  if (!response.ok) {
    const errorBody: ErrorResponse = await response.json().catch(() => ({
      error: { code: "UNKNOWN", message: "An unknown error occurred" },
    }));
    throw errorBody;
  }

  if (response.status === 204) {
    return undefined as T;
  }

  return response.json();
}

export function apiUrl(path: string): string {
  return `${BASE_URL}${path}`;
}

export function getDownloadUrl(path: string): string {
  const url = apiUrl(path);
  const token = accessToken;
  if (token) {
    const separator = url.includes("?") ? "&" : "?";
    return `${url}${separator}token=${encodeURIComponent(token)}`;
  }
  return url;
}

interface UploadResult<T> {
  ok: boolean;
  status: number;
  data?: T;
  error?: ErrorResponse;
}

export interface UploadHandle<T> {
  promise: Promise<T>;
  abort: () => void;
}

// uploadFileWithProgress uses XMLHttpRequest so the browser can report upload
// progress. Fetch does not expose upload progress.
export function uploadFileWithProgress<T>(
  path: string,
  formData: FormData,
  onProgress?: (loaded: number, total: number) => void
): UploadHandle<T> {
  let xhr: XMLHttpRequest | null = null;

  const perform = (token: string | null): Promise<UploadResult<T>> =>
    new Promise((resolve) => {
      const request = new XMLHttpRequest();
      xhr = request;
      request.open("POST", apiUrl(path));
      if (token) {
        request.setRequestHeader("Authorization", `Bearer ${token}`);
      }

      request.upload.onprogress = (event) => {
        if (event.lengthComputable && onProgress) {
          onProgress(event.loaded, event.total);
        }
      };

      request.onload = () => {
        if (request.status >= 200 && request.status < 300) {
          let data: T | undefined;
          try {
            data = request.responseText ? (JSON.parse(request.responseText) as T) : undefined;
          } catch {
            data = undefined;
          }
          resolve({ ok: true, status: request.status, data });
          return;
        }
        let error: ErrorResponse;
        try {
          error = JSON.parse(request.responseText) as ErrorResponse;
        } catch {
          error = { error: { code: "UNKNOWN", message: "Upload failed" } };
        }
        resolve({ ok: false, status: request.status, error });
      };

      request.onerror = () => {
        resolve({
          ok: false,
          status: 0,
          error: { error: { code: "NETWORK_ERROR", message: "Network error during upload" } },
        });
      };

      request.onabort = () => {
        resolve({
          ok: false,
          status: 0,
          error: { error: { code: "CANCELED", message: "Upload canceled" } },
        });
      };

      request.send(formData);
    });

  const promise = (async () => {
    let result = await perform(accessToken);

    if (!result.ok && result.status === 401 && refreshToken) {
      if (await refreshAccessToken()) {
        result = await perform(accessToken);
      } else {
        clearAuthTokens();
        onUnauthorized?.();
      }
    }

    if (!result.ok) {
      throw result.error;
    }
    return result.data as T;
  })();

  return {
    promise,
    abort: () => xhr?.abort(),
  };
}

export const api = {
  get: <T>(path: string) => request<T>("GET", path),
  post: <T>(path: string, body?: unknown) => request<T>("POST", path, body),
  patch: <T>(path: string, body?: unknown) => request<T>("PATCH", path, body),
  del: <T>(path: string) => request<T>("DELETE", path),
  upload: <T>(path: string, formData: FormData) =>
    request<T>("POST", path, formData, { rawResponse: false }),
};
