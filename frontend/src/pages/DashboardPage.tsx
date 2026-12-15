import {
  useState,
  useEffect,
  useRef,
  useCallback,
  type FormEvent,
} from "react";
import {
  Link,
  useParams,
  useNavigate,
  useSearchParams,
} from "react-router-dom";
import { useAuth } from "../store/useAuth";
import { fileService, type UploadConflictStrategy } from "../services/files";
import { folderService } from "../services/folders";
import { driveService } from "../services/drive";
import { shortcutPath } from "../utils/drivePath";
import { errorMessage } from "../utils/errorMessage";
import { batchService } from "../services/batch";
import { shareService } from "../services/shares";
import { getAccessToken } from "../services/api";
import { useUploadQueue } from "../hooks/useUploadQueue";
import SearchPanel from "../components/SearchPanel";
import TagDialog from "../components/TagDialog";
import UploadQueuePanel from "../components/UploadQueuePanel";
import { SvgIcon } from "../components/icons";
import { ICON_PATHS } from "../components/iconPaths";
import { planFolderUploads } from "../utils/folderUpload";
import {
  formatDate,
  formatSize,
  getExtension,
  getFileType,
} from "../utils/fileTypes";
import type {
  BatchItemType,
  DriveShortcut,
  File as AppFile,
  Folder,
  SearchResultItem,
  ShareLink,
} from "../types";
import styles from "./DashboardPage.module.css";

interface BreadcrumbItem {
  id: string | null;
  name: string;
}

interface ActionTarget {
  type: BatchItemType;
  id: string;
  name: string;
}

function selectionKey(type: BatchItemType, id: string): string {
  return `${type}:${id}`;
}

function getFileLocation(file: AppFile, crumbs: BreadcrumbItem[]): string {
  if (!file.parent_folder_id) return "Root";
  const path = crumbs.map((c) => c.name).join(" / ");
  return path || "Root";
}

export default function DashboardPage() {
  const { user, logout } = useAuth();
  const params = useParams();
  const folderPath = params["*"] || "";
  const pathSegments = folderPath ? folderPath.split("/").filter(Boolean) : [];
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const shortcutPreview = searchParams.get("preview");
  const [recent, setRecent] = useState<DriveShortcut[]>([]);
  const [favoritePending, setFavoritePending] = useState<string | null>(null);
  const [actionError, setActionError] = useState("");
  const fileInputRef = useRef<HTMLInputElement>(null);
  const folderInputRef = useRef<HTMLInputElement>(null);
  const dragDepthRef = useRef(0);
  const searchWrapRef = useRef<HTMLDivElement>(null);
  const [uploadConflict, setUploadConflict] = useState<UploadConflictStrategy>("rename");
  const [dragActive, setDragActive] = useState(false);
  const [folderPlanning, setFolderPlanning] = useState(false);

  const [files, setFiles] = useState<AppFile[]>([]);
  const [folders, setFolders] = useState<Folder[]>([]);
  const [breadcrumbs, setBreadcrumbs] = useState<BreadcrumbItem[]>([
    { id: null, name: "Root" },
  ]);
  const [currentFolderId, setCurrentFolderId] = useState<string | null>(null);
  const [currentFolderParentId, setCurrentFolderParentId] = useState<
    string | null
  >(null);
  const [resolving, setResolving] = useState(true);

  const [showCreateDialog, setShowCreateDialog] = useState(false);
  const [newFolderName, setNewFolderName] = useState("");

  const [renameTarget, setRenameTarget] = useState<ActionTarget | null>(null);
  const [renameValue, setRenameValue] = useState("");
  const [showExtWarning, setShowExtWarning] = useState(false);
  const [pendingRenameValue, setPendingRenameValue] = useState("");

  const [moveTargets, setMoveTargets] = useState<ActionTarget[] | null>(null);
  const [moveFolderStack, setMoveFolderStack] = useState<
    { id: string | null; name: string }[]
  >([{ id: null, name: "Root" }]);
  const [moveFolderList, setMoveFolderList] = useState<Folder[]>([]);
  const [moveLoading, setMoveLoading] = useState(false);
  const [moveError, setMoveError] = useState("");

  const [detailsFile, setDetailsFile] = useState<AppFile | null>(null);
  const [previewFile, setPreviewFile] = useState<AppFile | null>(null);

  const [selected, setSelected] = useState<Map<string, ActionTarget>>(
    new Map(),
  );
  const [batchDeleteOpen, setBatchDeleteOpen] = useState(false);
  const [batchError, setBatchError] = useState("");

  const [shareTarget, setShareTarget] = useState<ActionTarget | null>(null);
  const [shareExpiry, setShareExpiry] = useState("7d");
  const [sharePassword, setSharePassword] = useState("");
  const [shareMaxDownloads, setShareMaxDownloads] = useState("");
  const [shareCreating, setShareCreating] = useState(false);
  const [shareResult, setShareResult] = useState<ShareLink | null>(null);
  const [shareError, setShareError] = useState("");
  const [copied, setCopied] = useState(false);
  const [tagTarget, setTagTarget] = useState<ActionTarget | null>(null);

  const [searchQuery, setSearchQuery] = useState("");
  const [searchOpen, setSearchOpen] = useState(false);

  const pendingNavRef = useRef<{ id: string; name: string } | null>(null);
  const currentFolderNameRef = useRef("");

  useEffect(() => {
    if (!shortcutPreview) return;
    let active = true;
    fileService.get(shortcutPreview).then(
      (file) => {
        if (active) setPreviewFile(file);
      },
      (error) => {
        if (active) setActionError(errorMessage(error));
      },
    );
    return () => {
      active = false;
    };
  }, [shortcutPreview]);

  const reload = useCallback((fid: string | null) => {
    if (!fid) {
      driveService
        .recent(0, 4)
        .then((result) => setRecent(result.items))
        .catch(() => setRecent([]));
    }
    Promise.all([
      fileService.list({ folder_id: fid || undefined, limit: 100 }),
      folderService.list(fid || undefined),
    ])
      .then(([fileRes, folderRes]) => {
        setFiles(fileRes.items);
        setFolders(folderRes.items);
      })
      .catch(() => {
        setFiles([]);
        setFolders([]);
      });

    if (fid) {
      folderService
        .getAncestors(fid)
        .then((ancestors) => {
          setBreadcrumbs([
            { id: null, name: "Root" },
            ...ancestors.map((a) => ({ id: a.id, name: a.name })),
          ]);
        })
        .catch(() => setBreadcrumbs([{ id: null, name: "Root" }]));

      folderService
        .get(fid)
        .then((folder) => setCurrentFolderParentId(folder.parent_folder_id))
        .catch(() => setCurrentFolderParentId(null));
    } else {
      setBreadcrumbs([{ id: null, name: "Root" }]);
      setCurrentFolderParentId(null);
    }
  }, []);

  const reloadTimerRef = useRef<number | null>(null);
  const scheduleReload = useCallback(() => {
    if (reloadTimerRef.current) window.clearTimeout(reloadTimerRef.current);
    reloadTimerRef.current = window.setTimeout(
      () => reload(currentFolderId),
      400,
    );
  }, [reload, currentFolderId]);

  useEffect(() => {
    return () => {
      if (reloadTimerRef.current) window.clearTimeout(reloadTimerRef.current);
    };
  }, []);

  const uploadQueue = useUploadQueue(scheduleReload);

  useEffect(() => {
    const segments = folderPath ? folderPath.split("/").filter(Boolean) : [];

    // Navigating to the drive root is unambiguous: drop any stale pending
    // navigation first so it cannot be misapplied later.
    if (segments.length === 0) {
      pendingNavRef.current = null;
      // Route-to-state synchronization; the rest of the effect resolves
      // folder paths in async callbacks only.
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setCurrentFolderId(null);
      currentFolderNameRef.current = "";
      setResolving(false);
      return;
    }

    if (pendingNavRef.current) {
      const nav = pendingNavRef.current;
      pendingNavRef.current = null;
      setCurrentFolderId(nav.id);
      currentFolderNameRef.current = nav.name;
      setResolving(false);
      return;
    }

    setResolving(true);
    const pathStr = segments.join("/");
    folderService
      .resolveByPath(pathStr)
      .then((result) => {
        setCurrentFolderId(result.folder.id);
        currentFolderNameRef.current = result.folder.name;
        setResolving(false);
      })
      .catch(() => {
        const hash = user?.user_hash;
        if (hash) {
          window.history.pushState({}, "", `/${hash}`);
          window.dispatchEvent(new PopStateEvent("popstate"));
        }
        setResolving(false);
      });
  }, [folderPath, user?.user_hash]);

  useEffect(() => {
    if (!resolving) {
      // Data fetch for the current folder; state updates happen in async callbacks.
      // eslint-disable-next-line react-hooks/set-state-in-effect
      reload(currentFolderId);
    }
  }, [currentFolderId, resolving, reload]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setSelected(new Map());
  }, [currentFolderId]);

  useEffect(() => {
    if (!searchOpen) return;
    function handleClick(event: MouseEvent) {
      if (
        searchWrapRef.current &&
        !searchWrapRef.current.contains(event.target as Node)
      ) {
        setSearchOpen(false);
      }
    }
    document.addEventListener("mousedown", handleClick);
    return () => document.removeEventListener("mousedown", handleClick);
  }, [searchOpen]);

  const setFolderInputRef = useCallback((input: HTMLInputElement | null) => {
    folderInputRef.current = input;
    if (!input) return;
    input.setAttribute("webkitdirectory", "");
    input.setAttribute("directory", "");
  }, []);

  function closePreview() {
    setPreviewFile(null);
    if (shortcutPreview) {
      const nextParams = new URLSearchParams(searchParams);
      nextParams.delete("preview");
      setSearchParams(nextParams, { replace: true });
    }
    if (!currentFolderId) {
      driveService
        .recent(0, 4)
        .then((result) => setRecent(result.items))
        .catch(() => {});
    }
  }

  async function openPreview(file: AppFile) {
    try {
      setPreviewFile(await fileService.get(file.id));
    } catch (error) {
      setActionError(errorMessage(error));
    }
  }

  async function toggleFavorite(kind: BatchItemType, item: AppFile | Folder) {
    setFavoritePending(selectionKey(kind, item.id));
    setActionError("");
    try {
      await driveService.setFavorite(kind, item.id, !item.is_favorite);
      const update = <T extends AppFile | Folder>(items: T[]): T[] =>
        items.map((entry) =>
          entry.id === item.id
            ? { ...entry, is_favorite: !item.is_favorite }
            : entry,
        );
      if (kind === "file") setFiles(update);
      else setFolders(update);
    } catch (error) {
      setActionError(errorMessage(error));
    } finally {
      setFavoritePending(null);
    }
  }

  function favoriteButton(kind: BatchItemType, item: AppFile | Folder) {
    const label = item.is_favorite ? "Remove favorite" : "Add favorite";
    return (
      <button
        type="button"
        className={styles.actionBtn}
        title={label}
        disabled={favoritePending !== null}
        aria-pressed={item.is_favorite}
        aria-label={`Favorite ${item.name}`}
        onClick={(event) => {
          event.stopPropagation();
          void toggleFavorite(kind, item);
        }}
      >
        <span aria-hidden="true">{item.is_favorite ? "★" : "☆"}</span>
      </button>
    );
  }

  function navigateToFolder(fid: string | null, fname?: string) {
    const hash = user?.user_hash;
    if (!hash) return;

    if (fid && fname) {
      pendingNavRef.current = { id: fid, name: fname };
      const newPath =
        pathSegments.length > 0
          ? [...pathSegments, encodeURIComponent(fname)].join("/")
          : encodeURIComponent(fname);
      navigate(`/${hash}/${newPath}`);
    } else {
      navigate(`/${hash}`);
    }
  }

  function navigateToParent(parentFid: string | null) {
    if (!parentFid || pathSegments.length <= 1) {
      navigateToFolder(null);
      return;
    }
    const parentPath = pathSegments.slice(0, -1).join("/");
    const parentCrumb =
      breadcrumbs.length > 1 ? breadcrumbs[breadcrumbs.length - 2] : null;
    if (parentCrumb && parentCrumb.id) {
      pendingNavRef.current = { id: parentCrumb.id, name: parentCrumb.name };
    }
    const hash = user?.user_hash;
    if (hash) {
      navigate(`/${hash}/${parentPath}`);
    }
  }

  async function handleCreateFolder(e: FormEvent) {
    e.preventDefault();
    if (!newFolderName.trim()) return;
    try {
      await folderService.create(newFolderName.trim(), currentFolderId);
      setNewFolderName("");
      setShowCreateDialog(false);
      reload(currentFolderId);
    } catch {
      // error handled silently
    }
  }

  function handleUpload(e: React.ChangeEvent<HTMLInputElement>) {
    const selectedFiles = Array.from(e.target.files ?? []);
    if (selectedFiles.length === 0) return;
    uploadQueue.enqueue(selectedFiles, currentFolderId, uploadConflict);
    e.target.value = "";
  }

  async function handleFolderUpload(e: React.ChangeEvent<HTMLInputElement>) {
    const selectedFiles = Array.from(e.target.files ?? []);
    e.target.value = "";
    if (selectedFiles.length === 0) return;

    setFolderPlanning(true);
    setActionError("");
    try {
      const targets = await planFolderUploads(selectedFiles, currentFolderId, {
        listFolders: async (parentId) =>
          (await folderService.list(parentId ?? undefined)).items,
        createFolder: (name, parentId) => folderService.create(name, parentId),
      });
      uploadQueue.enqueueTargets(targets, uploadConflict);
      reload(currentFolderId);
    } catch (error) {
      setActionError(errorMessage(error));
    } finally {
      setFolderPlanning(false);
    }
  }

  function isFileDrag(event: React.DragEvent<HTMLElement>): boolean {
    return Array.from(event.dataTransfer.types).includes("Files");
  }

  function handleDragEnter(event: React.DragEvent<HTMLDivElement>) {
    if (!isFileDrag(event)) return;
    event.preventDefault();
    dragDepthRef.current += 1;
    setDragActive(true);
  }

  function handleDragOver(event: React.DragEvent<HTMLDivElement>) {
    if (!dragActive && !isFileDrag(event)) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = "copy";
  }

  function handleDragLeave(event: React.DragEvent<HTMLDivElement>) {
    if (!dragActive) return;
    event.preventDefault();
    dragDepthRef.current = Math.max(0, dragDepthRef.current - 1);
    if (dragDepthRef.current === 0) setDragActive(false);
  }

  function handleDrop(event: React.DragEvent<HTMLDivElement>) {
    if (!dragActive && !isFileDrag(event)) return;
    event.preventDefault();
    dragDepthRef.current = 0;
    setDragActive(false);
    const droppedFiles = Array.from(event.dataTransfer.files);
    if (droppedFiles.length > 0) {
      uploadQueue.enqueue(droppedFiles, currentFolderId, uploadConflict);
    }
  }

  async function handleDownload(fileId: string) {
    try {
      await fileService.get(fileId);
    } catch (error) {
      setActionError(errorMessage(error));
      return;
    }
    const url = fileService.downloadUrl(fileId);
    const a = document.createElement("a");
    a.href = url;
    a.click();
  }

  async function handleDeleteFile(fileId: string) {
    try {
      await fileService.delete(fileId);
      reload(currentFolderId);
    } catch {
      // error handled silently
    }
  }

  async function handleDeleteFolder(folderId: string) {
    try {
      await folderService.delete(folderId);
      reload(currentFolderId);
    } catch {
      // error handled silently
    }
  }

  function openRename(type: BatchItemType, id: string, name: string) {
    setRenameTarget({ type, id, name });
    setRenameValue(name);
  }

  async function performRename(
    id: string,
    type: BatchItemType,
    newName: string,
  ) {
    try {
      if (type === "file") {
        await fileService.update(id, { name: newName });
      } else {
        await folderService.update(id, { name: newName });
      }
      setRenameTarget(null);
      setRenameValue("");
      reload(currentFolderId);

      if (type === "folder" && id === currentFolderId) {
        const hash = user?.user_hash;
        if (hash) {
          const newPath = [
            ...pathSegments.slice(0, -1),
            encodeURIComponent(newName),
          ].join("/");
          navigate(`/${hash}/${newPath}`);
        }
      }
    } catch {
      // error handled silently
    }
  }

  function handleRename(e: FormEvent) {
    e.preventDefault();
    if (!renameTarget || !renameValue.trim()) return;
    const newName = renameValue.trim();
    if (renameTarget.type === "file") {
      const oldExt = getExtension(renameTarget.name);
      const newExt = getExtension(newName);
      if (oldExt && newExt && oldExt !== newExt) {
        setPendingRenameValue(newName);
        setShowExtWarning(true);
        return;
      }
    }
    performRename(renameTarget.id, renameTarget.type, newName);
  }

  function confirmExtChange() {
    if (!renameTarget || !pendingRenameValue) return;
    performRename(renameTarget.id, renameTarget.type, pendingRenameValue);
    setShowExtWarning(false);
    setPendingRenameValue("");
  }

  function openMove(type: BatchItemType, id: string, name: string) {
    setMoveTargets([{ type, id, name }]);
    resetMoveBrowser();
  }

  function openBatchMove() {
    if (selected.size === 0) return;
    setMoveTargets(Array.from(selected.values()));
    resetMoveBrowser();
  }

  function resetMoveBrowser() {
    setMoveFolderStack([{ id: null, name: "Root" }]);
    setMoveFolderList([]);
    setMoveError("");
    loadMoveFolders(null);
  }

  function closeMoveDialog() {
    setMoveTargets(null);
    setMoveFolderStack([{ id: null, name: "Root" }]);
    setMoveFolderList([]);
    setMoveError("");
  }

  function currentMoveFolderId(): string | null {
    return moveFolderStack[moveFolderStack.length - 1]?.id ?? null;
  }

  async function loadMoveFolders(parentId: string | null) {
    setMoveLoading(true);
    try {
      const res = await folderService.list(parentId || undefined);
      setMoveFolderList(res.items);
    } catch {
      setMoveFolderList([]);
    } finally {
      setMoveLoading(false);
    }
  }

  function moveNavigateToFolder(fid: string, name: string) {
    setMoveFolderStack((prev) => [...prev, { id: fid, name }]);
    loadMoveFolders(fid);
  }

  function moveNavigateUp() {
    if (moveFolderStack.length <= 1) return;
    const newStack = moveFolderStack.slice(0, -1);
    setMoveFolderStack(newStack);
    loadMoveFolders(newStack[newStack.length - 1]?.id ?? null);
  }

  async function handleMoveHere() {
    if (!moveTargets || moveTargets.length === 0) return;
    const destFolderId = currentMoveFolderId();
    setMoveError("");
    try {
      const result = await batchService.move(
        moveTargets.map((target) => ({ type: target.type, id: target.id })),
        destFolderId,
      );
      if (result.succeeded > 0) {
        reload(currentFolderId);
      }
      if (result.failed.length > 0) {
        const failedKeys = new Set(
          result.failed.map((failure) =>
            selectionKey(failure.type, failure.id),
          ),
        );
        setMoveTargets((current) =>
          current
            ? current.filter((target) =>
                failedKeys.has(selectionKey(target.type, target.id)),
              )
            : null,
        );
        setSelected((current) => {
          const next = new Map<string, ActionTarget>();
          for (const [key, target] of current) {
            if (failedKeys.has(key)) next.set(key, target);
          }
          return next;
        });
        setMoveError(`${result.failed.length} item(s) could not be moved.`);
        return;
      }
      setSelected(new Map());
      closeMoveDialog();
    } catch (err) {
      setMoveError(errorMessage(err));
    }
  }

  function toggleSelected(type: BatchItemType, id: string, name: string) {
    setSelected((prev) => {
      const key = selectionKey(type, id);
      const next = new Map(prev);
      if (next.has(key)) {
        next.delete(key);
      } else if (next.size < 100) {
        next.set(key, { type, id, name });
      }
      return next;
    });
  }

  function clearSelection() {
    setSelected(new Map());
  }

  const viewEntries: ActionTarget[] = [
    ...folders.map((folder) => ({
      type: "folder" as const,
      id: folder.id,
      name: folder.name,
    })),
    ...files.map((file) => ({
      type: "file" as const,
      id: file.id,
      name: file.name,
    })),
  ];
  const allSelected =
    viewEntries.length > 0 &&
    viewEntries.every((entry) =>
      selected.has(selectionKey(entry.type, entry.id)),
    );

  function toggleSelectAll() {
    if (allSelected) {
      setSelected(new Map());
      return;
    }
    const next = new Map<string, ActionTarget>();
    for (const entry of viewEntries.slice(0, 100)) {
      next.set(selectionKey(entry.type, entry.id), entry);
    }
    setSelected(next);
  }

  function handleBatchDownload() {
    if (selected.size === 0) return;
    const entries = Array.from(selected.values());
    const fileIds = entries
      .filter((entry) => entry.type === "file")
      .map((entry) => entry.id);
    const folderIds = entries
      .filter((entry) => entry.type === "folder")
      .map((entry) => entry.id);
    const a = document.createElement("a");
    a.href = batchService.archiveUrl(fileIds, folderIds);
    a.click();
  }

  async function handleBatchDelete() {
    if (selected.size === 0) return;
    setBatchError("");
    try {
      const result = await batchService.delete(
        Array.from(selected.values()).map((entry) => ({
          type: entry.type,
          id: entry.id,
        })),
      );
      if (result.succeeded > 0) {
        reload(currentFolderId);
      }
      if (result.failed.length > 0) {
        const failedKeys = new Set(
          result.failed.map((failure) =>
            selectionKey(failure.type, failure.id),
          ),
        );
        setSelected((current) => {
          const next = new Map<string, ActionTarget>();
          for (const [key, target] of current) {
            if (failedKeys.has(key)) next.set(key, target);
          }
          return next;
        });
        setBatchError(`${result.failed.length} item(s) could not be deleted.`);
        return;
      }
      setBatchDeleteOpen(false);
      clearSelection();
    } catch (err) {
      setBatchError(errorMessage(err));
    }
  }

  function openShare(type: BatchItemType, id: string, name: string) {
    setShareTarget({ type, id, name });
    setShareResult(null);
    setShareExpiry("7d");
    setSharePassword("");
    setShareMaxDownloads("");
    setShareError("");
    setCopied(false);
  }

  function closeShareDialog() {
    setShareTarget(null);
    setShareResult(null);
    setShareExpiry("7d");
    setSharePassword("");
    setShareMaxDownloads("");
    setShareError("");
    setCopied(false);
  }

  function shareExpiresAt(): string | null {
    const now = Date.now();
    switch (shareExpiry) {
      case "1h":
        return new Date(now + 60 * 60 * 1000).toISOString();
      case "1d":
        return new Date(now + 24 * 60 * 60 * 1000).toISOString();
      case "7d":
        return new Date(now + 7 * 24 * 60 * 60 * 1000).toISOString();
      case "30d":
        return new Date(now + 30 * 24 * 60 * 60 * 1000).toISOString();
      default:
        return null;
    }
  }

  async function handleCreateShare(e: FormEvent) {
    e.preventDefault();
    if (!shareTarget) return;

    const maxDownloads = shareMaxDownloads.trim()
      ? Number(shareMaxDownloads)
      : null;
    if (
      maxDownloads !== null &&
      (!Number.isInteger(maxDownloads) || maxDownloads < 1)
    ) {
      setShareError("Download limit must be a positive whole number.");
      return;
    }

    setShareCreating(true);
    setShareError("");
    try {
      const link = await shareService.create({
        resource_type: shareTarget.type,
        resource_id: shareTarget.id,
        permission: "read",
        expires_at: shareExpiresAt(),
        password: sharePassword || undefined,
        max_downloads: maxDownloads,
      });
      setShareResult(link);
    } catch (err) {
      setShareError(errorMessage(err));
    } finally {
      setShareCreating(false);
    }
  }

  async function copyShareLink() {
    if (!shareResult) return;
    const url = shareService.pageUrl(shareResult.token);
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      setShareError("Copy failed. Select the link and copy it manually.");
    }
  }

  async function handleOpenSearchFolder(item: SearchResultItem) {
    try {
      const [folder, ancestors] = await Promise.all([
        folderService.get(item.id),
        folderService.getAncestors(item.id),
      ]);
      const hash = user?.user_hash;
      if (!hash) return;

      // Already viewing this folder: navigating would push a duplicate history
      // entry and leave a stale pendingNavRef behind.
      if (folder.id === currentFolderId) {
        setSearchOpen(false);
        return;
      }

      const path = ancestors
        .map((ancestor) => encodeURIComponent(ancestor.name))
        .join("/");
      pendingNavRef.current = { id: folder.id, name: folder.name };
      setSearchOpen(false);
      navigate(path ? `/${hash}/${path}` : `/${hash}`);
    } catch {
      // Keep the panel open when the folder is no longer available.
    }
  }

  async function handleOpenSearchFile(item: SearchResultItem) {
    try {
      const file = await fileService.get(item.id);
      setPreviewFile(file);
      setSearchOpen(false);
    } catch {
      // Keep the panel open when the file is no longer available.
    }
  }

  if (resolving) {
    return (
      <div className={styles.container}>
        <div className={styles.empty}>
          <p>Loading...</p>
        </div>
      </div>
    );
  }

  const hasContent = folders.length > 0 || files.length > 0;

  return (
    <div className={styles.container}>
      <header className={styles.header}>
        <span className={styles.logo}>NuoNetDisk</span>
        <div className={styles.headerActions}>
          {user?.is_admin && (
            <span className={styles.linkBtn} onClick={() => navigate("/admin")}>
              Admin Panel
            </span>
          )}
          <span
            className={styles.userInfo}
            onClick={() => navigate("/profile")}
          >
            {user?.avatar_url && (
              <img
                src={`${user.avatar_url}?token=${encodeURIComponent(getAccessToken() || "")}`}
                alt=""
                className={styles.userAvatar}
              />
            )}
            <span className={styles.userName}>{user?.display_name}</span>
          </span>
          <button className={styles.logoutBtn} onClick={logout}>
            Sign Out
          </button>
        </div>
      </header>

      <div className={styles.toolbar}>
        <button
          className={styles.toolbarBtn}
          onClick={() => setShowCreateDialog(true)}
        >
          + New Folder
        </button>
        <button
          className={styles.toolbarBtn}
          onClick={() => fileInputRef.current?.click()}
        >
          Upload Files
        </button>
        <button
          className={styles.toolbarBtn}
          onClick={() => folderInputRef.current?.click()}
          disabled={folderPlanning}
        >
          {folderPlanning ? "Preparing..." : "Upload Folder"}
        </button>
        <label className={styles.conflictPicker}>
          <span className={styles.conflictLabel}>Conflicts</span>
          <select
            className={styles.conflictSelect}
            value={uploadConflict}
            onChange={(event) => setUploadConflict(event.target.value as UploadConflictStrategy)}
            aria-label="Upload conflict policy"
          >
            <option value="rename">Keep both</option>
            <option value="replace">Replace</option>
            <option value="skip">Skip</option>
            <option value="error">Stop with error</option>
          </select>
        </label>
        <div className={styles.searchWrap} ref={searchWrapRef}>
          <div className={styles.searchBox}>
            <span className={styles.searchIcon}>
              <SvgIcon path={ICON_PATHS.search} size={16} />
            </span>
            <input
              className={styles.searchInput}
              type="search"
              value={searchQuery}
              onChange={(event) => {
                setSearchQuery(event.target.value);
                setSearchOpen(true);
              }}
              onFocus={() => setSearchOpen(true)}
              onKeyDown={(event) => {
                if (event.key === "Escape") {
                  setSearchOpen(false);
                  event.currentTarget.blur();
                }
              }}
              placeholder="Search files and folders"
              aria-label="Search files and folders"
            />
            {searchQuery && (
              <button
                className={styles.searchClear}
                onClick={() => setSearchQuery("")}
                aria-label="Clear search"
              >
                <SvgIcon path={ICON_PATHS.close} size={14} />
              </button>
            )}
          </div>

          {searchOpen && (
            <SearchPanel
              query={searchQuery}
              onQueryChange={setSearchQuery}
              onClose={() => setSearchOpen(false)}
              onOpenFolder={handleOpenSearchFolder}
              onOpenFile={handleOpenSearchFile}
            />
          )}
        </div>
        <input
          ref={fileInputRef}
          data-testid="file-upload-input"
          className={styles.hiddenInput}
          type="file"
          multiple
          onChange={handleUpload}
        />
        <input
          ref={setFolderInputRef}
          data-testid="folder-upload-input"
          className={styles.hiddenInput}
          type="file"
          multiple
          onChange={(event) => void handleFolderUpload(event)}
        />
        <div className={styles.toolbarRight}>
          <Link to="/favorites" className={styles.recycleBinBtn}>
            Favorites
          </Link>
          <Link to="/recent" className={styles.recycleBinBtn}>
            Recent
          </Link>
          <Link to="/media" className={styles.recycleBinBtn}>
            Media
          </Link>
          <Link to="/storage-insights" className={styles.recycleBinBtn}>
            Insights
          </Link>
          <Link
            to={`/requests${currentFolderId ? `?folder=${currentFolderId}` : ""}`}
            className={styles.recycleBinBtn}
          >
            Requests
          </Link>
          <Link to="/team-spaces" className={styles.recycleBinBtn}>
            Teams
          </Link>
          <Link to="/activity" className={styles.recycleBinBtn}>
            Activity
          </Link>
          <a href="/shares" className={styles.recycleBinBtn}>
            Shares
          </a>
          <a href="/recycle-bin" className={styles.recycleBinBtn}>
            Recycle Bin
          </a>
        </div>
      </div>

      {actionError && (
        <p className={styles.actionError} role="alert">
          {actionError}
        </p>
      )}
      {!currentFolderId && recent.length > 0 && (
        <section
          className={styles.recentFiles}
          aria-labelledby="recent-heading"
        >
          <h2 id="recent-heading">Recent files</h2>
          <ul>
            {recent.map((item) => (
              <li key={item.id}>
                <Link to={shortcutPath(user?.user_hash ?? "", item)}>
                  {item.name}
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}
      <div className={styles.breadcrumb}>
        {breadcrumbs.map((item, i) => (
          <span
            key={item.id ?? "root"}
            style={{ display: "flex", alignItems: "center", gap: "0.4rem" }}
          >
            {i > 0 && <span className={styles.breadcrumbSep}>/</span>}
            {i === breadcrumbs.length - 1 ? (
              <span className={styles.breadcrumbCurrent}>{item.name}</span>
            ) : (
              <span
                className={styles.breadcrumbLink}
                onClick={() => {
                  const targetPath = pathSegments.slice(0, i).join("/");
                  const hash = user?.user_hash;
                  if (!hash) return;
                  if (item.id) {
                    pendingNavRef.current = { id: item.id, name: item.name };
                  }
                  navigate(targetPath ? `/${hash}/${targetPath}` : `/${hash}`);
                }}
              >
                {item.name}
              </span>
            )}
          </span>
        ))}
      </div>

      {selected.size > 0 && (
        <div className={styles.batchBar}>
          <span className={styles.batchCount}>{selected.size} selected</span>
          <div className={styles.batchActions}>
            <button className={styles.batchBtn} onClick={handleBatchDownload}>
              Download ZIP
            </button>
            <button className={styles.batchBtn} onClick={openBatchMove}>
              Move
            </button>
            <button
              className={`${styles.batchBtn} ${styles.batchDanger}`}
              onClick={() => {
                setBatchError("");
                setBatchDeleteOpen(true);
              }}
            >
              Delete
            </button>
            <button
              className={`${styles.batchBtn} ${styles.batchClear}`}
              onClick={clearSelection}
            >
              Clear
            </button>
          </div>
        </div>
      )}

      <div
        data-testid="drive-content"
        className={dragActive ? `${styles.content} ${styles.contentDragging}` : styles.content}
        onDragEnter={handleDragEnter}
        onDragOver={handleDragOver}
        onDragLeave={handleDragLeave}
        onDrop={handleDrop}
      >
        {dragActive && (
          <div className={styles.dropOverlay} role="status">
            <div className={styles.dropOverlayInner}>
              <span className={styles.dropIcon}>
                <SvgIcon path={ICON_PATHS.upload} size={24} />
              </span>
              <strong>Drop files to upload</strong>
              <span>
                They will be added to {breadcrumbs[breadcrumbs.length - 1]?.name || "Root"} using
                the selected conflict policy.
              </span>
            </div>
          </div>
        )}
        {!hasContent && !currentFolderId ? (
          <div className={styles.empty}>
            <div className={styles.emptyIcon}>&#128193;</div>
            <p>This folder is empty</p>
            <p style={{ fontSize: "0.85rem" }}>
              Upload files or create a folder to get started
            </p>
          </div>
        ) : (
          <div className={styles.gridTable}>
            {currentFolderId && (
              <div
                className={styles.gridRow}
                onClick={() => navigateToParent(currentFolderParentId)}
              >
                <span className={styles.selectCell}></span>
                <span className={styles.rowIcon}>
                  <SvgIcon path={ICON_PATHS.parentUp} />
                </span>
                <span
                  className={styles.rowName}
                  style={{ fontStyle: "italic", color: "var(--muted)" }}
                >
                  ..
                </span>
                <span className={styles.rowSize}></span>
                <span className={styles.rowDate}></span>
                <span className={styles.rowActions}></span>
              </div>
            )}

            {hasContent && (
              <>
                <div className={styles.gridHeader}>
                  <label className={styles.selectCell}>
                    <input
                      type="checkbox"
                      className={styles.checkbox}
                      checked={allSelected}
                      onChange={toggleSelectAll}
                      aria-label="Select all items in this folder"
                    />
                  </label>
                  <span></span>
                  <span>Name</span>
                  <span>Size</span>
                  <span>Date</span>
                  <span>Actions</span>
                </div>

                {folders.map((f) => (
                  <div
                    key={f.id}
                    className={styles.gridRow}
                    onClick={() => navigateToFolder(f.id, f.name)}
                  >
                    <label
                      className={styles.selectCell}
                      onClick={(e) => e.stopPropagation()}
                    >
                      <input
                        type="checkbox"
                        className={styles.checkbox}
                        checked={selected.has(selectionKey("folder", f.id))}
                        onChange={() => toggleSelected("folder", f.id, f.name)}
                        aria-label={`Select folder ${f.name}`}
                      />
                    </label>
                    <span className={styles.rowIcon}>
                      <SvgIcon path={ICON_PATHS.folder} />
                    </span>
                    <span className={styles.rowName}>{f.name}</span>
                    <span className={styles.rowSize}>-</span>
                    <span className={styles.rowDate}>
                      {formatDate(f.created_at)}
                    </span>
                    <span className={styles.rowActions}>
                      {favoriteButton("folder", f)}
                      <button
                        className={styles.actionBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          setTagTarget({ type: "folder", id: f.id, name: f.name });
                        }}
                        title="Tags"
                        aria-label={`Edit tags for ${f.name}`}
                      >
                        <SvgIcon path={ICON_PATHS.tag} />
                      </button>
                      <button
                        className={styles.actionBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          openShare("folder", f.id, f.name);
                        }}
                        title="Share"
                      >
                        <SvgIcon path={ICON_PATHS.share} />
                      </button>
                      <button
                        className={styles.actionBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          openRename("folder", f.id, f.name);
                        }}
                        title="Rename"
                      >
                        <SvgIcon path={ICON_PATHS.rename} />
                      </button>
                      <button
                        className={styles.actionBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          openMove("folder", f.id, f.name);
                        }}
                        title="Move"
                      >
                        <SvgIcon path={ICON_PATHS.move} />
                      </button>
                      <button
                        className={styles.actionBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          handleDeleteFolder(f.id);
                        }}
                        title="Delete"
                      >
                        <SvgIcon path={ICON_PATHS.delete} />
                      </button>
                    </span>
                  </div>
                ))}

                {files.map((f) => (
                  <div
                    key={f.id}
                    className={styles.gridRow}
                    onClick={() => void openPreview(f)}
                  >
                    <label
                      className={styles.selectCell}
                      onClick={(e) => e.stopPropagation()}
                    >
                      <input
                        type="checkbox"
                        className={styles.checkbox}
                        checked={selected.has(selectionKey("file", f.id))}
                        onChange={() => toggleSelected("file", f.id, f.name)}
                        aria-label={`Select file ${f.name}`}
                      />
                    </label>
                    <span className={styles.rowIcon}>
                      <SvgIcon
                        path={
                          ICON_PATHS[
                            getFileType(
                              getExtension(f.name),
                            ) as keyof typeof ICON_PATHS
                          ] || ICON_PATHS.generic
                        }
                      />
                    </span>
                    <span className={styles.rowName}>{f.name}</span>
                    <span className={styles.rowSize}>{formatSize(f.size)}</span>
                    <span className={styles.rowDate}>
                      {formatDate(f.created_at)}
                    </span>
                    <span className={styles.rowActions}>
                      {favoriteButton("file", f)}
                      <button
                        className={styles.actionBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          setTagTarget({ type: "file", id: f.id, name: f.name });
                        }}
                        title="Tags"
                        aria-label={`Edit tags for ${f.name}`}
                      >
                        <SvgIcon path={ICON_PATHS.tag} />
                      </button>
                      <Link
                        className={styles.actionBtn}
                        to={`/file/${f.id}/versions`}
                        aria-label={`Version history for ${f.name}`}
                        title="Version history"
                        onClick={(event) => event.stopPropagation()}
                      >
                        <SvgIcon path={ICON_PATHS.restore} />
                      </Link>
                      <button
                        className={styles.actionBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          setDetailsFile(f);
                        }}
                        title="Details"
                      >
                        <SvgIcon path={ICON_PATHS.details} />
                      </button>
                      <button
                        className={styles.actionBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          openShare("file", f.id, f.name);
                        }}
                        title="Share"
                      >
                        <SvgIcon path={ICON_PATHS.share} />
                      </button>
                      <button
                        className={styles.actionBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          openRename("file", f.id, f.name);
                        }}
                        title="Rename"
                      >
                        <SvgIcon path={ICON_PATHS.rename} />
                      </button>
                      <button
                        className={styles.actionBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          openMove("file", f.id, f.name);
                        }}
                        title="Move"
                      >
                        <SvgIcon path={ICON_PATHS.move} />
                      </button>
                      <button
                        className={styles.downloadBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          handleDownload(f.id);
                        }}
                        title="Download"
                      >
                        <SvgIcon path={ICON_PATHS.download} />
                      </button>
                      <button
                        className={styles.actionBtn}
                        onClick={(e) => {
                          e.stopPropagation();
                          handleDeleteFile(f.id);
                        }}
                        title="Delete"
                      >
                        <SvgIcon path={ICON_PATHS.delete} />
                      </button>
                    </span>
                  </div>
                ))}
              </>
            )}
          </div>
        )}
      </div>

      {showCreateDialog && (
        <div
          className={styles.dialog}
          onClick={() => setShowCreateDialog(false)}
        >
          <div
            className={styles.dialogCard}
            onClick={(e) => e.stopPropagation()}
          >
            <h2 className={styles.dialogTitle}>New Folder</h2>
            <form onSubmit={handleCreateFolder}>
              <input
                className={styles.dialogInput}
                type="text"
                value={newFolderName}
                onChange={(e) => setNewFolderName(e.target.value)}
                placeholder="Folder Name"
                autoFocus
              />
              <div className={styles.dialogActions}>
                <button
                  type="button"
                  className={styles.dialogCancel}
                  onClick={() => setShowCreateDialog(false)}
                >
                  Cancel
                </button>
                <button type="submit" className={styles.dialogConfirm}>
                  Create
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {renameTarget && (
        <div className={styles.dialog} onClick={() => setRenameTarget(null)}>
          <div
            className={styles.dialogCard}
            onClick={(e) => e.stopPropagation()}
          >
            <h2 className={styles.dialogTitle}>
              Rename {renameTarget.type === "file" ? "file" : "folder"}
            </h2>
            <form onSubmit={handleRename}>
              <input
                className={styles.dialogInput}
                type="text"
                value={renameValue}
                onChange={(e) => setRenameValue(e.target.value)}
                placeholder="New name"
                autoFocus
              />
              <div className={styles.dialogActions}>
                <button
                  type="button"
                  className={styles.dialogCancel}
                  onClick={() => setRenameTarget(null)}
                >
                  Cancel
                </button>
                <button type="submit" className={styles.dialogConfirm}>
                  Rename
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {showExtWarning && (
        <div className={styles.dialog}>
          <div className={styles.dialogCard}>
            <h2 className={styles.dialogTitle}>Change file extension?</h2>
            <p
              style={{
                marginBottom: "1rem",
                color: "var(--muted)",
                fontSize: "0.9rem",
                lineHeight: "1.5",
              }}
            >
              You are about to change the extension from{" "}
              <strong>{getExtension(renameTarget?.name || "")}</strong> to{" "}
              <strong>{getExtension(pendingRenameValue)}</strong>. This may make
              the file unusable. Are you sure?
            </p>
            <div className={styles.dialogActions}>
              <button
                type="button"
                className={styles.dialogCancel}
                onClick={() => {
                  setShowExtWarning(false);
                  setPendingRenameValue("");
                }}
              >
                Cancel
              </button>
              <button
                type="button"
                className={styles.dialogConfirm}
                onClick={confirmExtChange}
              >
                Confirm
              </button>
            </div>
          </div>
        </div>
      )}

      {moveTargets && (
        <div className={styles.dialog} onClick={closeMoveDialog}>
          <div
            className={styles.moveDialogCard}
            onClick={(e) => e.stopPropagation()}
          >
            <h2 className={styles.dialogTitle}>
              {moveTargets.length === 1 ? (
                <>Move &ldquo;{moveTargets[0].name}&rdquo;</>
              ) : (
                `Move ${moveTargets.length} items`
              )}
            </h2>

            <div className={styles.moveBreadcrumb}>
              <span
                className={styles.moveBreadcrumbLink}
                onClick={() => {
                  setMoveFolderStack([{ id: null, name: "Root" }]);
                  loadMoveFolders(null);
                }}
              >
                Root
              </span>
              {moveFolderStack.slice(1).map((item, i) => (
                <span
                  key={item.id ?? "root"}
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: "0.25rem",
                  }}
                >
                  <span className={styles.breadcrumbSep}>/</span>
                  {i === moveFolderStack.length - 2 ? (
                    <span className={styles.moveBreadcrumbCurrent}>
                      {item.name}
                    </span>
                  ) : (
                    <span
                      className={styles.moveBreadcrumbLink}
                      onClick={() => {
                        const newStack = moveFolderStack.slice(0, i + 2);
                        setMoveFolderStack(newStack);
                        loadMoveFolders(
                          newStack[newStack.length - 1]?.id ?? null,
                        );
                      }}
                    >
                      {item.name}
                    </span>
                  )}
                </span>
              ))}
            </div>

            <div className={styles.moveFolderList}>
              {moveFolderStack.length > 1 && (
                <div className={styles.moveFolderItem} onClick={moveNavigateUp}>
                  <span className={styles.moveFolderIcon}>&#128281;</span>
                  <span>..</span>
                </div>
              )}
              {moveLoading ? (
                <div className={styles.moveEmpty}>Loading...</div>
              ) : moveFolderList.length === 0 ? (
                <div className={styles.moveEmpty}>No subfolders</div>
              ) : (
                moveFolderList.map((folder) => (
                  <div
                    key={folder.id}
                    className={styles.moveFolderItem}
                    onClick={() => moveNavigateToFolder(folder.id, folder.name)}
                  >
                    <span className={styles.moveFolderIcon}>&#128193;</span>
                    <span>{folder.name}</span>
                  </div>
                ))
              )}
            </div>

            {moveError && <p className={styles.errorText}>{moveError}</p>}

            <div className={styles.dialogActions}>
              <button
                type="button"
                className={styles.dialogCancel}
                onClick={closeMoveDialog}
              >
                Cancel
              </button>
              <button
                type="button"
                className={styles.dialogConfirm}
                onClick={handleMoveHere}
              >
                Move here
              </button>
            </div>
          </div>
        </div>
      )}

      {detailsFile && (
        <div className={styles.dialog} onClick={() => setDetailsFile(null)}>
          <div
            className={styles.detailsCard}
            onClick={(e) => e.stopPropagation()}
          >
            <h2 className={styles.dialogTitle}>File details</h2>
            <table className={styles.detailsTable}>
              <tbody>
                <tr>
                  <td className={styles.detailsLabel}>Name</td>
                  <td className={styles.detailsValue}>{detailsFile.name}</td>
                </tr>
                <tr>
                  <td className={styles.detailsLabel}>Size</td>
                  <td className={styles.detailsValue}>
                    {formatSize(detailsFile.size)}
                  </td>
                </tr>
                <tr>
                  <td className={styles.detailsLabel}>Location</td>
                  <td className={styles.detailsValue}>
                    {getFileLocation(detailsFile, breadcrumbs)}
                  </td>
                </tr>

                <tr>
                  <td className={styles.detailsLabel}>Created</td>
                  <td className={styles.detailsValue}>
                    {formatDate(detailsFile.created_at)}
                  </td>
                </tr>
                <tr>
                  <td className={styles.detailsLabel}>Updated</td>
                  <td className={styles.detailsValue}>
                    {formatDate(detailsFile.updated_at)}
                  </td>
                </tr>
              </tbody>
            </table>
            <div className={styles.dialogActions}>
              <button
                type="button"
                className={styles.dialogConfirm}
                onClick={() => setDetailsFile(null)}
              >
                Close
              </button>
            </div>
          </div>
        </div>
      )}

      {previewFile && (
        <div className={styles.dialog} onClick={closePreview}>
          <div
            className={styles.previewCard}
            onClick={(e) => e.stopPropagation()}
          >
            <div className={styles.previewHeader}>
              <div className={styles.previewInfo}>
                <h2 className={styles.dialogTitle}>{previewFile.name}</h2>
                <span className={styles.previewMeta}>
                  {formatSize(previewFile.size)}
                </span>
              </div>
              <button
                className={styles.actionBtn}
                onClick={(e) => {
                  e.stopPropagation();
                  void handleDownload(previewFile.id);
                }}
                title="Download"
              >
                <SvgIcon path={ICON_PATHS.download} />
              </button>
            </div>
            <div className={styles.previewBody}>
              {previewFile.mime_type.startsWith("image/") ? (
                <img
                  src={fileService.previewUrl(previewFile.id)}
                  alt={previewFile.name}
                  className={styles.previewImage}
                />
              ) : previewFile.mime_type.startsWith("video/") ? (
                <video
                  controls
                  className={styles.previewMedia}
                  src={fileService.previewUrl(previewFile.id)}
                >
                  Your browser does not support video preview.
                </video>
              ) : previewFile.mime_type.startsWith("audio/") ? (
                <audio
                  controls
                  className={styles.previewAudio}
                  src={fileService.previewUrl(previewFile.id)}
                >
                  Your browser does not support audio preview.
                </audio>
              ) : previewFile.mime_type === "application/pdf" ||
                previewFile.mime_type.startsWith("text/") ? (
                <iframe
                  src={fileService.previewUrl(previewFile.id)}
                  className={styles.previewIframe}
                  title="File preview"
                />
              ) : (
                <div className={styles.previewUnsupported}>
                  <p>Preview not available for this file type.</p>
                  <p className={styles.previewUnsupportedHint}>
                    <button
                      className={styles.dialogConfirm}
                      onClick={() => handleDownload(previewFile.id)}
                    >
                      Download file
                    </button>
                  </p>
                </div>
              )}
            </div>
            <div className={styles.dialogActions}>
              <button
                type="button"
                className={styles.dialogConfirm}
                onClick={closePreview}
              >
                Close
              </button>
            </div>
          </div>
        </div>
      )}

      {batchDeleteOpen && (
        <div
          className={styles.dialog}
          onClick={() => setBatchDeleteOpen(false)}
        >
          <div
            className={styles.dialogCard}
            onClick={(e) => e.stopPropagation()}
          >
            <h2 className={styles.dialogTitle}>
              Delete {selected.size} item{selected.size === 1 ? "" : "s"}?
            </h2>
            <p className={styles.dialogText}>
              The selected files and folders will be moved to the recycle bin.
              Folder contents are included.
            </p>
            {batchError && <p className={styles.errorText}>{batchError}</p>}
            <div className={styles.dialogActions}>
              <button
                type="button"
                className={styles.dialogCancel}
                onClick={() => setBatchDeleteOpen(false)}
              >
                Cancel
              </button>
              <button
                type="button"
                className={styles.deleteBtn}
                onClick={handleBatchDelete}
              >
                Delete
              </button>
            </div>
          </div>
        </div>
      )}

      {shareTarget && (
        <div className={styles.dialog} onClick={closeShareDialog}>
          <div
            className={styles.dialogCard}
            onClick={(e) => e.stopPropagation()}
          >
            <h2 className={styles.dialogTitle}>
              Share &ldquo;{shareTarget.name}&rdquo;
            </h2>

            {shareResult ? (
              <>
                <p className={styles.dialogText}>
                  Anyone with this link can view{" "}
                  {shareTarget.type === "file"
                    ? "the file"
                    : "the folder and download its files"}
                  .
                </p>
                <div className={styles.shareLinkRow}>
                  <input
                    className={styles.dialogInput}
                    readOnly
                    value={shareService.pageUrl(shareResult.token)}
                    onFocus={(e) => e.target.select()}
                  />
                  <button
                    type="button"
                    className={styles.copyBtn}
                    onClick={copyShareLink}
                  >
                    {copied ? "Copied" : "Copy"}
                  </button>
                </div>
                <div className={styles.shareMeta}>
                  {shareResult.password_protected && (
                    <span>Password protected</span>
                  )}
                  <span>
                    {shareResult.max_downloads
                      ? `Limit ${shareResult.max_downloads} downloads`
                      : "Unlimited downloads"}
                  </span>
                  <span>
                    {shareResult.expires_at
                      ? `Expires ${new Date(shareResult.expires_at).toLocaleString()}`
                      : "Never expires"}
                  </span>
                </div>
                {shareError && <p className={styles.errorText}>{shareError}</p>}
                <div className={styles.dialogActions}>
                  <button
                    type="button"
                    className={styles.dialogCancel}
                    onClick={closeShareDialog}
                  >
                    Done
                  </button>
                  <a
                    className={styles.dialogConfirm}
                    href={shareService.pageUrl(shareResult.token)}
                    target="_blank"
                    rel="noreferrer"
                  >
                    Open link
                  </a>
                </div>
              </>
            ) : (
              <form onSubmit={handleCreateShare}>
                <div className={styles.formField}>
                  <label className={styles.formLabel} htmlFor="share-expiry">
                    Link expires
                  </label>
                  <select
                    id="share-expiry"
                    className={styles.formSelect}
                    value={shareExpiry}
                    onChange={(e) => setShareExpiry(e.target.value)}
                  >
                    <option value="1h">In 1 hour</option>
                    <option value="1d">In 1 day</option>
                    <option value="7d">In 7 days</option>
                    <option value="30d">In 30 days</option>
                    <option value="never">Never</option>
                  </select>
                </div>

                <div className={styles.formField}>
                  <label className={styles.formLabel} htmlFor="share-password">
                    Password (optional)
                  </label>
                  <input
                    id="share-password"
                    className={styles.formInput}
                    type="password"
                    value={sharePassword}
                    onChange={(e) => setSharePassword(e.target.value)}
                    placeholder="Require a password to open"
                    maxLength={128}
                  />
                </div>

                <div className={styles.formField}>
                  <label className={styles.formLabel} htmlFor="share-limit">
                    Download limit (optional)
                  </label>
                  <input
                    id="share-limit"
                    className={styles.formInput}
                    type="number"
                    min={1}
                    value={shareMaxDownloads}
                    onChange={(e) => setShareMaxDownloads(e.target.value)}
                    placeholder="Unlimited"
                  />
                </div>

                {shareError && <p className={styles.errorText}>{shareError}</p>}

                <div className={styles.dialogActions}>
                  <button
                    type="button"
                    className={styles.dialogCancel}
                    onClick={closeShareDialog}
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    className={styles.dialogConfirm}
                    disabled={shareCreating}
                  >
                    {shareCreating ? "Creating..." : "Create link"}
                  </button>
                </div>
              </form>
            )}
          </div>
        </div>
      )}

      {tagTarget && (
        <TagDialog target={tagTarget} onClose={() => setTagTarget(null)} />
      )}

      <UploadQueuePanel
        items={uploadQueue.items}
        onCancel={uploadQueue.cancel}
        onRetry={uploadQueue.retry}
        onDismiss={uploadQueue.dismiss}
        onClearFinished={uploadQueue.clearFinished}
      />
    </div>
  );
}
