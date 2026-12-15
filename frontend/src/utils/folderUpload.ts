import type { Folder } from "../types";

export interface FolderUploadTarget {
  file: File;
  parentFolderId: string | null;
}

interface FolderUploadDeps {
  listFolders: (parentId: string | null) => Promise<Folder[]>;
  createFolder: (name: string, parentId: string | null) => Promise<Folder>;
}

function relativeSegments(file: File): string[] {
  const relative = (file as File & { webkitRelativePath?: string }).webkitRelativePath || file.name;
  return relative.split("/").filter(Boolean);
}

export async function planFolderUploads(
  files: File[],
  rootFolderId: string | null,
  deps: FolderUploadDeps
): Promise<FolderUploadTarget[]> {
  const folderCache = new Map<string, Folder[]>();
  const pathCache = new Map<string, string>();
  async function children(parentId: string | null): Promise<Folder[]> {
    const key = parentId ?? "root";
    const cached = folderCache.get(key);
    if (cached) return cached;
    const loaded = await deps.listFolders(parentId);
    folderCache.set(key, loaded);
    return loaded;
  }

  async function ensureFolder(parentId: string | null, name: string): Promise<string> {
    const fullPath = `${parentId ?? "root"}/${name}`;
    const cachedId = pathCache.get(fullPath);
    if (cachedId) return cachedId;

    const existing = (await children(parentId)).find(folder => folder.name === name);
    if (existing) {
      pathCache.set(fullPath, existing.id);
      return existing.id;
    }

    try {
      const created = await deps.createFolder(name, parentId);
      folderCache.set(parentId ?? "root", [...(await children(parentId)), created]);
      pathCache.set(fullPath, created.id);
      return created.id;
    } catch (error) {
      const refreshed = await deps.listFolders(parentId);
      folderCache.set(parentId ?? "root", refreshed);
      const raced = refreshed.find(folder => folder.name === name);
      if (!raced) throw error;
      pathCache.set(fullPath, raced.id);
      return raced.id;
    }
  }

  const targets: FolderUploadTarget[] = [];
  for (const file of files) {
    const segments = relativeSegments(file);
    if (segments.length <= 1) {
      targets.push({ file, parentFolderId: rootFolderId });
      continue;
    }

    let parentId = rootFolderId;
    for (const segment of segments.slice(0, -1)) {
      parentId = await ensureFolder(parentId, segment);
    }
    targets.push({ file, parentFolderId: parentId });
  }
  return targets;
}

export function folderDisplayPath(file: File): string {
  return (file as File & { webkitRelativePath?: string }).webkitRelativePath || file.name;
}

