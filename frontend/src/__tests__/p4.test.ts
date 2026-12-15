import { beforeEach, describe, expect, it, vi } from "vitest";
import type { SmartFilter } from "../types";
import {
  applySmartFilter,
  buildSmartFilterInput,
  DEFAULT_SEARCH_FILTERS,
  makeSortValue,
  sizePresetKey,
  splitSortValue,
  type SearchSortValue,
} from "../utils/searchFilters";

const uploadMock = vi.hoisted(() => vi.fn());

vi.mock("../services/api", () => ({
  api: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
    del: vi.fn(),
  },
  getDownloadUrl: vi.fn(),
  uploadFileWithProgress: uploadMock,
}));

import { fileService } from "../services/files";

describe("search smart filter helpers", () => {
  it("maps filter state to the smart filter payload", () => {
    const payload = buildSmartFilterInput("  Recent files  ", "  report ", {
      type: "file",
      category: "document",
      sizeMin: 1024,
      sizeMax: 104857600,
      updatedWithinDays: 30,
      sort: "updated_at:desc",
      tagId: "tag-1",
    });

    expect(payload).toEqual({
      name: "Recent files",
      q: "report",
      type: "file",
      category: "document",
      size_min: 1024,
      size_max: 104857600,
      updated_within_days: 30,
      sort: "updated_at",
      order: "desc",
      tag_id: "tag-1",
    });
  });

  it("applies a saved smart filter back to search state", () => {
    const saved: SmartFilter = {
      id: "filter-1",
      name: "Recent images",
      q: "trip",
      type: "file",
      category: "image",
      size_min: 0,
      size_max: 1048575,
      updated_within_days: 7,
      sort: "size",
      order: "desc",
      tag_id: "tag-2",
      created_at: "2026-12-15T00:00:00Z",
      updated_at: "2026-12-15T00:00:00Z",
    };

    expect(applySmartFilter(saved)).toEqual({
      query: "trip",
      filters: {
        type: "file",
        category: "image",
        sizeMin: 0,
        sizeMax: 1048575,
        updatedWithinDays: 7,
        sort: "size:desc",
        tagId: "tag-2",
      },
    });
  });

  it("normalizes invalid saved filter values", () => {
    expect(splitSortValue("invalid:value" as SearchSortValue)).toEqual({ sort: "name", order: "asc" });
    expect(makeSortValue(undefined, undefined)).toBe("name:asc");
    expect(sizePresetKey(null, null)).toBe("");
    expect(sizePresetKey(DEFAULT_SEARCH_FILTERS.sizeMin, DEFAULT_SEARCH_FILTERS.sizeMax)).toBe("");
  });
});

describe("upload conflict queries", () => {
  beforeEach(() => {
    uploadMock.mockReset();
    uploadMock.mockReturnValue({ promise: Promise.resolve({}), abort: vi.fn() });
  });

  it("sends the selected conflict policy with the upload", () => {
    const file = new File(["content"], "report.txt");
    fileService.uploadWithProgress(file, "folder-1", undefined, "replace");

    expect(uploadMock).toHaveBeenCalledTimes(1);
    const [path, sentFile] = uploadMock.mock.calls[0] as [string, File];
    const url = new URL(path, "http://localhost");
    expect(url.pathname).toBe("/files");
    expect(url.searchParams.get("name")).toBe("report.txt");
    expect(url.searchParams.get("parent_folder_id")).toBe("folder-1");
    expect(url.searchParams.get("conflict")).toBe("replace");
    expect(sentFile).toBe(file);
  });

  it("defaults to the backend conflict error policy", () => {
    fileService.upload(new File(["content"], "plain.txt"));

    const [path] = uploadMock.mock.calls[0] as [string];
    const url = new URL(path, "http://localhost");
    expect(url.searchParams.get("conflict")).toBe("error");
  });
});
