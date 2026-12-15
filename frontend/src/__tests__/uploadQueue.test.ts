import { describe, it, expect } from "vitest";
import {
  createUploadItem,
  uploadQueueReducer,
  type UploadQueueItem,
  type UploadStatus,
} from "../hooks/uploadQueueReducer";

function makeItem(id: string, status: UploadStatus = "queued"): UploadQueueItem {
  return {
    id,
    file: new File(["content"], `${id}.txt`),
    name: `${id}.txt`,
    size: 7,
    parentFolderId: "folder-1",
    conflict: "rename",
    progress: 0,
    status,
  };
}

describe("uploadQueueReducer", () => {
  it("enqueues items in order", () => {
    const state = uploadQueueReducer([], { type: "enqueue", items: [makeItem("a"), makeItem("b")] });
    expect(state.map((item) => item.id)).toEqual(["a", "b"]);
    expect(state.every((item) => item.status === "queued")).toBe(true);
  });

  it("starts only queued items", () => {
    const state = uploadQueueReducer([makeItem("a")], { type: "start", id: "a" });
    expect(state[0].status).toBe("uploading");

    const again = uploadQueueReducer(state, { type: "start", id: "a" });
    expect(again).toBe(state);
  });

  it("tracks progress and caps it at 100", () => {
    const started = uploadQueueReducer([makeItem("a")], { type: "start", id: "a" });
    const halfway = uploadQueueReducer(started, { type: "progress", id: "a", loaded: 50, total: 100 });
    expect(halfway[0].progress).toBe(50);

    const over = uploadQueueReducer(halfway, { type: "progress", id: "a", loaded: 200, total: 100 });
    expect(over[0].progress).toBe(100);
  });

  it("marks uploads successful and records errors", () => {
    const started = uploadQueueReducer([makeItem("a")], { type: "start", id: "a" });
    const success = uploadQueueReducer(started, { type: "success", id: "a" });
    expect(success[0].status).toBe("success");
    expect(success[0].progress).toBe(100);

    const failed = uploadQueueReducer(started, { type: "failed", id: "a", message: "Network error" });
    expect(failed[0].status).toBe("error");
    expect(failed[0].error).toBe("Network error");
  });

  it("ignores late results after cancellation", () => {
    const started = uploadQueueReducer([makeItem("a")], { type: "start", id: "a" });
    const canceled = uploadQueueReducer(started, { type: "cancel", id: "a" });
    expect(canceled[0].status).toBe("canceled");

    const lateError = uploadQueueReducer(canceled, { type: "failed", id: "a", message: "aborted" });
    expect(lateError[0].status).toBe("canceled");
  });

  it("retries failed and canceled items", () => {
    const started = uploadQueueReducer([makeItem("a")], { type: "start", id: "a" });
    const failed = uploadQueueReducer(started, {
      type: "failed",
      id: "a",
      message: "error",
    });
    expect(failed[0].status).toBe("error");

    const canceled = uploadQueueReducer([makeItem("a", "canceled")], { type: "retry", id: "a" });
    expect(canceled[0].status).toBe("queued");
    expect(canceled[0].progress).toBe(0);

    const success = uploadQueueReducer([makeItem("a", "success")], { type: "retry", id: "a" });
    expect(success[0].status).toBe("success");
  });

  it("clears finished items but keeps active uploads", () => {
    const state = [
      makeItem("queued", "queued"),
      makeItem("uploading", "uploading"),
      makeItem("success", "success"),
      makeItem("error", "error"),
    ];
    const cleared = uploadQueueReducer(state, { type: "clearFinished" });
    expect(cleared.map((item) => item.id)).toEqual(["queued", "uploading"]);
  });

  it("dismisses a single item", () => {
    const state = [makeItem("a"), makeItem("b")];
    const next = uploadQueueReducer(state, { type: "dismiss", id: "a" });
    expect(next.map((item) => item.id)).toEqual(["b"]);
  });
});

describe("createUploadItem", () => {
  it("captures the file and destination folder", () => {
    const file = new File(["hello"], "report.pdf");
    const item = createUploadItem(file, "folder-9");

    expect(item.file).toBe(file);
    expect(item.name).toBe("report.pdf");
    expect(item.size).toBe(5);
    expect(item.parentFolderId).toBe("folder-9");
    expect(item.status).toBe("queued");
    expect(item.progress).toBe(0);
    expect(item.id).not.toBe("");
  });

  it("creates unique IDs", () => {
    const file = new File(["x"], "a.txt");
    expect(createUploadItem(file, null).id).not.toBe(createUploadItem(file, null).id);
  });
});
