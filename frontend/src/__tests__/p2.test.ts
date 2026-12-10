import { describe, expect, it } from "vitest";
import { requestService } from "../services/requests";
import type { MediaType, PublicUploadRequest, UploadRequest } from "../types";

describe("P2 request links", () => {
  it("builds a public request URL without exposing an API path", () => {
    expect(requestService.pageUrl("example-token")).toBe(
      `${window.location.origin}/r/example-token`,
    );
  });

  it("models public and owner request fields separately", () => {
    const publicRequest: PublicUploadRequest = {
      title: "Trip photos",
      description: "Upload your favorites",
      requires_password: true,
      expires_at: "2026-12-31T00:00:00.000Z",
      remaining_uses: 2,
      max_file_size: 50,
    };
    const ownerRequest: UploadRequest = {
      id: "request-id",
      title: publicRequest.title,
      description: publicRequest.description,
      token: "owner-only-token",
      destination_folder_id: null,
      requires_password: true,
      expires_at: publicRequest.expires_at,
      max_uses: 2,
      use_count: 0,
      remaining_uses: 2,
      max_file_size: 50,
      is_revoked: false,
      created_at: "2026-12-10T00:00:00.000Z",
      updated_at: "2026-12-10T00:00:00.000Z",
    };

    expect(ownerRequest.token).not.toBe(publicRequest.title);
  });
});

describe("media types", () => {
  it("accepts the API media filters", () => {
    const types: MediaType[] = ["image", "video", "audio"];
    expect(types).toHaveLength(3);
  });
});
