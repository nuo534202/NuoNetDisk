import type { AuthTokenResponse, ErrorResponse } from "../types";

const BASE_URL =
  import.meta.env.VITE_API_BASE_URL || "http://localhost:8080/api/v1";

let accessToken: string | null = null;
let refreshToken: string | null = null;
let onUnauthorized: (() => void) | null = null;
let sessionVersion = 0;
let refreshInFlight: { version: number; result: Promise<boolean> } | null =
  null;

export function setAuthTokens(access: string, refresh: string) {
  sessionVersion++;
  storeTokens(access, refresh);
}

function storeTokens(access: string, refresh: string) {
  accessToken = access;
  refreshToken = refresh;
  sessionStorage.setItem("access_token", access);
  sessionStorage.setItem("refresh_token", refresh);
}

export function clearAuthTokens() {
  sessionVersion++;
  accessToken = null;
  refreshToken = null;
  sessionStorage.removeItem("access_token");
  sessionStorage.removeItem("refresh_token");
}

export function getAccessToken(): string | null {
  return accessToken;
}

export function setOnUnauthorized(handler: () => void) {
  onUnauthorized = handler;
}

function refreshAccessToken(): Promise<boolean> {
  const token = refreshToken;
  const version = sessionVersion;
  if (!token) return Promise.resolve(false);
  if (refreshInFlight?.version === version) return refreshInFlight.result;
  const result = fetch(`${BASE_URL}/auth/refresh`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ refresh_token: token }),
  })
    .then(async (response) => {
      if (sessionVersion !== version) return false;
      if (response.status === 400 || response.status === 401) {
        clearAuthTokens();
        onUnauthorized?.();
        return false;
      }
      if (!response.ok)
        throw new Error("Could not refresh your session. Please try again.");
      const data: AuthTokenResponse = await response.json();
      if (sessionVersion !== version) return false;
      storeTokens(data.access_token, data.refresh_token);
      return true;
    })
    .finally(() => {
      if (refreshInFlight?.version === version) refreshInFlight = null;
    });
  refreshInFlight = { version, result };
  return result;
}

async function retryAuthorization(version: number, sentRefresh: string | null) {
  if (version !== sessionVersion || !sentRefresh || !refreshToken) return false;
  if (sentRefresh === refreshToken && !(await refreshAccessToken()))
    return false;
  return version === sessionVersion;
}

async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  options?: { skipAuth?: boolean; rawResponse?: boolean },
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

  const sentVersion = sessionVersion;
  const sentRefresh = refreshToken;
  let response: Response;
  try {
    response = await fetch(url, fetchOptions);
  } catch {
    throw {
      error: {
        code: "NETWORK_ERROR",
        message: "Unable to reach the server. Please try again later.",
      },
    } satisfies ErrorResponse;
  }

  if (response.status === 401 && !options?.skipAuth && refreshToken) {
    if (await retryAuthorization(sentVersion, sentRefresh)) {
      headers["Authorization"] = `Bearer ${accessToken}`;
      response = await fetch(url, fetchOptions);
    }
  }

  if (options?.rawResponse) {
    return response as unknown as T;
  }

  if (!response.ok) {
    throw await responseError(response);
  }

  if (response.status === 204) {
    return undefined as T;
  }

  return response.json();
}

async function responseError(response: Response): Promise<ErrorResponse> {
  const body = await response.text().catch(() => "");
  try {
    if (body) {
      const parsed = JSON.parse(body) as ErrorResponse;
      if (parsed?.error?.message) return parsed;
    }
  } catch {
    // Nginx and some proxies return HTML error pages. Continue to a useful
    // status-specific message instead of exposing a generic parser failure.
  }

  const unavailable =
    response.status === 502 ||
    response.status === 503 ||
    response.status === 504;
  return {
    error: {
      code: unavailable ? "SERVICE_UNAVAILABLE" : "UNEXPECTED_RESPONSE",
      message: unavailable
        ? "The server is unavailable. Please try again later."
        : `The server returned an unexpected response (${response.status}).`,
    },
  };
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
export interface UploadOptions {
  headers?: Record<string, string>;
  skipAuth?: boolean;
}

export function uploadFileWithProgress<T>(
  path: string,
  file: Blob,
  onProgress?: (loaded: number, total: number) => void,
  options?: UploadOptions,
): UploadHandle<T> {
  let xhr: XMLHttpRequest | null = null;
  let canceled = false;

  const perform = (token: string | null): Promise<UploadResult<T>> =>
    new Promise((resolve) => {
      const request = new XMLHttpRequest();
      xhr = request;
      request.open("POST", apiUrl(path));
      request.setRequestHeader("Content-Type", "application/octet-stream");
      for (const [name, value] of Object.entries(options?.headers ?? {})) {
        request.setRequestHeader(name, value);
      }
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
            data = request.responseText
              ? (JSON.parse(request.responseText) as T)
              : undefined;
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
          error: {
            error: {
              code: "NETWORK_ERROR",
              message: "Network error during upload",
            },
          },
        });
      };

      request.onabort = () => {
        resolve({
          ok: false,
          status: 0,
          error: { error: { code: "CANCELED", message: "Upload canceled" } },
        });
      };

      request.send(file);
    });

  const promise = (async () => {
    const sentVersion = sessionVersion;
    const sentRefresh = refreshToken;
    let result = await perform(options?.skipAuth ? null : accessToken);
    if (
      !options?.skipAuth &&
      !canceled &&
      result.status === 401 &&
      (await retryAuthorization(sentVersion, sentRefresh)) &&
      !canceled
    ) {
      result = await perform(accessToken);
    }
    if (canceled)
      throw { error: { code: "CANCELED", message: "Upload canceled" } };
    if (!result.ok) {
      throw result.error;
    }
    return result.data as T;
  })();

  return {
    promise,
    abort: () => {
      canceled = true;
      xhr?.abort();
    },
  };
}

export const api = {
  publicGet: <T>(path: string) =>
    request<T>("GET", path, undefined, { skipAuth: true }),
  publicPost: <T>(path: string, body: unknown) =>
    request<T>("POST", path, body, { skipAuth: true }),
  get: <T>(path: string) => request<T>("GET", path),
  post: <T>(path: string, body?: unknown) => request<T>("POST", path, body),
  put: <T>(path: string, body?: unknown) => request<T>("PUT", path, body),
  patch: <T>(path: string, body?: unknown) => request<T>("PATCH", path, body),
  del: <T>(path: string) => request<T>("DELETE", path),
  upload: <T>(path: string, formData: FormData) =>
    request<T>("POST", path, formData, { rawResponse: false }),
};
