import { afterEach, describe, it, expect } from "vitest";
import { batchService } from "../services/batch";
import { clearAuthTokens, setAuthTokens } from "../services/api";
import { formatSize, getExtension, getFileType } from "../utils/fileTypes";

describe("batchService.archiveUrl", () => {
  afterEach(() => {
    clearAuthTokens();
  });

  it("includes selected file and folder IDs", () => {
    setAuthTokens("jwt-token", "refresh-token");
    const url = batchService.archiveUrl(["file-1", "file-2"], ["folder-1"]);
    const parsed = new URL(url);

    expect(parsed.pathname).toContain("/batch/archive");
    expect(parsed.searchParams.get("files")).toBe("file-1,file-2");
    expect(parsed.searchParams.get("folders")).toBe("folder-1");
    expect(parsed.searchParams.get("token")).toBe("jwt-token");
  });

  it("works without an access token", () => {
    const url = batchService.archiveUrl(["file-1"], []);
    const parsed = new URL(url);

    expect(parsed.searchParams.get("files")).toBe("file-1");
    expect(parsed.searchParams.get("folders")).toBeNull();
    expect(parsed.searchParams.get("token")).toBeNull();
  });
});

describe("file type helpers", () => {
  it("formats sizes", () => {
    expect(formatSize(0)).toBe("0 B");
    expect(formatSize(1024)).toBe("1.0 KB");
    expect(formatSize(1024 * 1024)).toBe("1.0 MB");
  });

  it("extracts lowercase extensions", () => {
    expect(getExtension("Report.PDF")).toBe(".pdf");
    expect(getExtension("README")).toBe("");
  });

  it("maps extensions to icon categories", () => {
    expect(getFileType(".jpg")).toBe("image");
    expect(getFileType(".mp4")).toBe("video");
    expect(getFileType(".zip")).toBe("archive");
    expect(getFileType(".docx")).toBe("word");
    expect(getFileType(".unknown")).toBe("generic");
  });
});
