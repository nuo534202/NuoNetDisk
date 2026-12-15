import { describe, it, expect } from "vitest";
import { buildSearchQuery } from "../services/search";

describe("buildSearchQuery", () => {
  it("includes query and filters", () => {
    const qs = buildSearchQuery({
      q: "annual report",
      type: "file",
      category: "document",
      tag_id: "tag-1",
      size_min: 1024,
      size_max: 2048,
      updated_after: "2026-01-01T00:00:00Z",
      sort: "updated_at",
      order: "desc",
      offset: 20,
      limit: 50,
    });

    const params = new URLSearchParams(qs);
    expect(params.get("q")).toBe("annual report");
    expect(params.get("type")).toBe("file");
    expect(params.get("category")).toBe("document");
    expect(params.get("tag_id")).toBe("tag-1");
    expect(params.get("size_min")).toBe("1024");
    expect(params.get("size_max")).toBe("2048");
    expect(params.get("updated_after")).toBe("2026-01-01T00:00:00Z");
    expect(params.get("sort")).toBe("updated_at");
    expect(params.get("order")).toBe("desc");
    expect(params.get("offset")).toBe("20");
    expect(params.get("limit")).toBe("50");
  });

  it("omits empty and default values", () => {
    const qs = buildSearchQuery({ q: "", type: "all", category: "" });
    expect(qs).toBe("");
  });

  it("encodes special characters", () => {
    const qs = buildSearchQuery({ q: "50%_off & more" });
    const params = new URLSearchParams(qs);
    expect(params.get("q")).toBe("50%_off & more");
  });
});
