import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import {
  api,
  setAuthTokens,
  clearAuthTokens,
  getAccessToken,
} from "../services/api";

describe("API token management", () => {
  beforeEach(() => {
    clearAuthTokens();
  });

  it("should start with no access token", () => {
    expect(getAccessToken()).toBeNull();
  });

  it("should store and retrieve access token", () => {
    setAuthTokens("access-123", "refresh-456");
    expect(getAccessToken()).toBe("access-123");
  });

  it("should clear tokens on clearAuthTokens", () => {
    setAuthTokens("access-123", "refresh-456");
    clearAuthTokens();
    expect(getAccessToken()).toBeNull();
  });

  it("should update access token on multiple calls", () => {
    setAuthTokens("token-v1", "refresh-v1");
    setAuthTokens("token-v2", "refresh-v2");
    expect(getAccessToken()).toBe("token-v2");
  });
});

describe("API error responses", () => {
  const originalFetch = globalThis.fetch;

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("reports a clear message for an HTML 502 response", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response("<html><body>Bad Gateway</body></html>", {
        status: 502,
        headers: { "Content-Type": "text/html" },
      }),
    );

    await expect(api.publicPost("/auth/register", {})).rejects.toMatchObject({
      error: {
        code: "SERVICE_UNAVAILABLE",
        message: "The server is unavailable. Please try again later.",
      },
    });
  });

  it("reports a clear message when the server cannot be reached", async () => {
    globalThis.fetch = vi
      .fn()
      .mockRejectedValue(new TypeError("Failed to fetch"));

    await expect(api.publicPost("/auth/register", {})).rejects.toMatchObject({
      error: {
        code: "NETWORK_ERROR",
        message: "Unable to reach the server. Please try again later.",
      },
    });
  });
});
