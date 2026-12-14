import { describe, expect, it } from "vitest";
import { shareService } from "../services/shares";

describe("shareService.archiveUrl", () => {
  it("archives the shared root by default", () => {
    const url = new URL(shareService.archiveUrl("share-token"));

    expect(url.pathname).toBe("/api/v1/shares/token/share-token/archive");
    expect(url.searchParams.get("folder_id")).toBeNull();
  });

  it("archives the currently opened nested folder", () => {
    const url = new URL(
      shareService.archiveUrl("share-token", "access-token", "folder-id"),
    );

    expect(url.pathname).toBe("/api/v1/shares/token/share-token/archive");
    expect(url.searchParams.get("access")).toBe("access-token");
    expect(url.searchParams.get("folder_id")).toBe("folder-id");
  });
});
