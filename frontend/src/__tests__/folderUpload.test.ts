import { describe, expect, it, vi } from "vitest";
import type { Folder } from "../types";
import { folderDisplayPath, planFolderUploads } from "../utils/folderUpload";

function folder(id: string, name: string): Folder {
  return { id, name } as Folder;
}

function fileWithPath(path: string, content = "content"): File {
  const name = path.split("/").pop() || "file.txt";
  const file = new File([content], name);
  Object.defineProperty(file, "webkitRelativePath", { value: path });
  return file;
}

describe("planFolderUploads", () => {
  it("reuses existing nested folders and assigns each file to its parent", async () => {
    const listFolders = vi.fn(async (parentId: string | null) => {
      if (parentId === "current-folder") return [folder("photos", "Photos")];
      if (parentId === "photos") return [folder("year-2026", "2026")];
      return [];
    });
    const createFolder = vi.fn();

    const targets = await planFolderUploads(
      [
        fileWithPath("Photos/2026/a.jpg"),
        fileWithPath("Photos/2026/b.jpg"),
        fileWithPath("Photos/cover.jpg"),
        fileWithPath("root.txt"),
      ],
      "current-folder",
      { listFolders, createFolder },
    );

    expect(createFolder).not.toHaveBeenCalled();
    expect(listFolders).toHaveBeenCalledTimes(2);
    expect(targets.map((target) => target.parentFolderId)).toEqual([
      "year-2026",
      "year-2026",
      "photos",
      "current-folder",
    ]);
  });

  it("creates each missing folder once across multiple files", async () => {
    const created: Record<string, Folder> = {
      "root::Album": folder("album", "Album"),
      "album::2026": folder("album-2026", "2026"),
    };
    const listFolders = vi.fn(async () => []);
    const createFolder = vi.fn(async (name: string, parentId: string | null) => {
      const key = `${parentId ?? "root"}::${name}`;
      if (!created[key]) throw new Error(`Unexpected folder ${key}`);
      return created[key];
    });

    const targets = await planFolderUploads(
      [fileWithPath("Album/2026/one.jpg"), fileWithPath("Album/2026/two.jpg")],
      "root",
      { listFolders, createFolder },
    );

    expect(createFolder).toHaveBeenCalledTimes(2);
    expect(listFolders).toHaveBeenCalledTimes(2);
    expect(targets.map((target) => target.parentFolderId)).toEqual(["album-2026", "album-2026"]);
  });

  it("uses a refreshed folder list when another upload creates the folder first", async () => {
    let calls = 0;
    const listFolders = vi.fn(async () => {
      calls += 1;
      return calls === 1 ? [] : [folder("raced-id", "Shared")];
    });
    const createFolder = vi.fn(async () => {
      throw new Error("conflict");
    });

    const targets = await planFolderUploads([fileWithPath("Shared/report.txt")], null, {
      listFolders,
      createFolder,
    });

    expect(createFolder).toHaveBeenCalledTimes(1);
    expect(listFolders).toHaveBeenCalledTimes(2);
    expect(targets[0].parentFolderId).toBe("raced-id");
  });

  it("keeps files without a relative folder at the current folder", async () => {
    const targets = await planFolderUploads([new File(["x"], "plain.txt")], "here", {
      listFolders: vi.fn(async () => []),
      createFolder: vi.fn(),
    });

    expect(targets).toHaveLength(1);
    expect(targets[0].parentFolderId).toBe("here");
  });
});

describe("folderDisplayPath", () => {
  it("prefers the browser relative path", () => {
    expect(folderDisplayPath(fileWithPath("Album/2026/photo.jpg"))).toBe("Album/2026/photo.jpg");
  });
});
