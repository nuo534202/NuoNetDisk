import { describe, expect, it } from "vitest";
import type { DriveShortcut } from "../types";
import { shortcutPath } from "../utils/drivePath";
import { errorMessage } from "../utils/errorMessage";
import { formatSize } from "../utils/fileTypes";

const userHash = "abc12345";

function shortcut(kind: "file" | "folder", name: string, location: string, id = "file-id"): DriveShortcut {
  return {
    id,
    resource_type: kind,
    name,
    location,
    recorded_at: "2026-12-09T00:00:00.000Z",
  };
}

describe("drive shortcuts", () => {
  it("builds a preview path for a recent file", () => {
    expect(shortcutPath(userHash, shortcut("file", "report.txt", "Projects/Reports")))
      .toBe(`/${userHash}/Projects/Reports?preview=file-id`);
  });

  it("builds a folder path that includes the folder name", () => {
    expect(shortcutPath(userHash, shortcut("folder", "Photos", "2026")))
      .toBe(`/${userHash}/2026/Photos`);
  });

  it("encodes each path segment", () => {
    expect(shortcutPath(userHash, shortcut("folder", "Trip Photos", "")))
      .toBe(`/${userHash}/Trip%20Photos`);
  });
});

describe("drive error messages", () => {
  it("uses the API error message when present", () => {
    expect(errorMessage({ error: { code: "QUOTA_EXCEEDED", message: "Storage quota exceeded" } }))
      .toBe("Storage quota exceeded");
  });

  it("falls back to a readable message", () => {
    expect(errorMessage(new Error("Network offline"), "Retry the request"))
      .toBe("Network offline");
    expect(errorMessage(null, "Retry the request")).toBe("Retry the request");
  });
});

describe("storage formatting", () => {
  it("formats large quota values", () => {
    expect(formatSize(0)).toBe("0 B");
    expect(formatSize(1024)).toBe("1.0 KB");
    expect(formatSize(1024 ** 5)).toBe("1.0 PB");
  });
});
