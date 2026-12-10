import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link, useParams } from "react-router-dom";
import { teamService } from "../services/team";
import type { File as AppFile, TeamFolder, TeamSpace } from "../types";
import { errorMessage } from "../utils/errorMessage";
import { formatSize } from "../utils/fileTypes";
import styles from "./TeamPages.module.css";

interface Crumb {
  id: string | null;
  name: string;
}

export default function TeamSpacePage() {
  const { spaceId = "" } = useParams();
  const [space, setSpace] = useState<TeamSpace | null>(null);
  const [crumbs, setCrumbs] = useState<Crumb[]>([{ id: null, name: "Root" }]);
  const [folders, setFolders] = useState<TeamFolder[]>([]);
  const [files, setFiles] = useState<AppFile[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [folderName, setFolderName] = useState("");
  const [uploadProgress, setUploadProgress] = useState<number | null>(null);
  const [reloadKey, setReloadKey] = useState(0);
  const fileInput = useRef<HTMLInputElement>(null);
  const parentId = crumbs[crumbs.length - 1]?.id ?? null;
  const canEdit = space?.role === "owner" || space?.role === "editor";

  useEffect(() => {
    let active = true;
    Promise.all([
      teamService.getSpace(spaceId),
      teamService.folders(spaceId, parentId),
      teamService.files(spaceId, parentId),
    ])
      .then(
        ([spaceResult, folderResult, fileResult]) => {
          if (!active) return;
          setSpace(spaceResult);
          setFolders(folderResult.items);
          setFiles(fileResult.items);
          setError("");
        },
        (failure) => {
          if (active) setError(errorMessage(failure));
        },
      )
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [spaceId, parentId, reloadKey]);

  function reload() {
    setReloadKey((value) => value + 1);
  }

  function openFolder(folder: TeamFolder) {
    setCrumbs((current) => [...current, { id: folder.id, name: folder.name }]);
  }

  function navigateToCrumb(index: number) {
    setCrumbs((current) => current.slice(0, index + 1));
  }

  async function createFolder(event: FormEvent) {
    event.preventDefault();
    setError("");
    try {
      await teamService.createFolder(spaceId, folderName, parentId);
      setFolderName("");
      reload();
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  async function upload(selected: File | null) {
    if (!selected || !parentId) return;
    setUploadProgress(0);
    setError("");
    try {
      const transfer = teamService.upload(
        spaceId,
        parentId,
        selected,
        (loaded, total) => {
          if (total) setUploadProgress(Math.round((loaded / total) * 100));
        },
      );
      await transfer.promise;
      if (fileInput.current) fileInput.current.value = "";
      reload();
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setUploadProgress(null);
    }
  }

  async function renameFolder(folder: TeamFolder) {
    const name = window.prompt("Rename folder", folder.name);
    if (!name || name === folder.name) return;
    setError("");
    try {
      await teamService.updateFolder(spaceId, folder.id, { name });
      reload();
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  async function deleteFolder(folder: TeamFolder) {
    if (!window.confirm(`Delete folder "${folder.name}" and its contents?`))
      return;
    setError("");
    try {
      await teamService.deleteFolder(spaceId, folder.id);
      reload();
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  async function renameFile(file: AppFile) {
    const name = window.prompt("Rename file", file.name);
    if (!name || name === file.name) return;
    setError("");
    try {
      await teamService.updateFile(spaceId, file.id, { name });
      reload();
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  async function deleteFile(file: AppFile) {
    if (!window.confirm(`Move "${file.name}" to the owner's recycle bin?`))
      return;
    setError("");
    try {
      await teamService.deleteFile(spaceId, file.id);
      reload();
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  return (
    <main className={styles.page}>
      <header className={styles.header}>
        <div>
          <p className={styles.eyebrow}>Team space</p>
          <h1>{space?.name ?? "Loading..."}</h1>
          {space && <span className={styles.badge}>{space.role}</span>}
        </div>
        <div className={styles.headerActions}>
          <Link to="/team-spaces" className={styles.back}>
            All spaces
          </Link>
          <Link to={`/team-spaces/${spaceId}/members`}>Members</Link>
        </div>
      </header>

      <div className={styles.toolbar}>
        {canEdit && (
          <>
            <button
              type="button"
              onClick={() => fileInput.current?.click()}
              disabled={uploadProgress !== null}
            >
              Upload file
            </button>
            <form onSubmit={createFolder}>
              <input
                value={folderName}
                onChange={(event) => setFolderName(event.target.value)}
                placeholder="New folder name"
                aria-label="New folder name"
                required
              />
              <button type="submit">Create folder</button>
            </form>
          </>
        )}
        <span className={styles.meta}>{space?.description}</span>
      </div>
      <input
        ref={fileInput}
        className={styles.fileInput}
        type="file"
        onChange={(event) => void upload(event.target.files?.[0] ?? null)}
      />
      {uploadProgress !== null && (
        <progress
          className={styles.progress}
          value={uploadProgress}
          max="100"
        />
      )}

      <nav className={styles.breadcrumbs} aria-label="Team folder path">
        {crumbs.map((crumb, index) => (
          <span key={crumb.id ?? "root"}>
            {index > 0 && <span>/</span>}
            {index === crumbs.length - 1 ? (
              <span className={styles.breadcrumbCurrent}>{crumb.name}</span>
            ) : (
              <button
                type="button"
                className={styles.breadcrumbButton}
                onClick={() => navigateToCrumb(index)}
              >
                {crumb.name}
              </button>
            )}
          </span>
        ))}
      </nav>

      <section className={styles.content}>
        {loading && <p role="status">Loading...</p>}
        {error && (
          <p className={styles.error} role="alert">
            {error}
          </p>
        )}
        {!loading && folders.length === 0 && files.length === 0 && (
          <p className={styles.empty}>This team folder is empty.</p>
        )}

        <ul className={styles.rowList}>
          {parentId && (
            <li className={styles.row}>
              <button
                type="button"
                onClick={() => navigateToCrumb(crumbs.length - 2)}
              >
                ..
              </button>
            </li>
          )}
          {folders.map((folder) => (
            <li key={folder.id} className={styles.row}>
              <div>
                <button
                  type="button"
                  className={styles.cardTitle}
                  onClick={() => openFolder(folder)}
                >
                  {folder.name}
                </button>
                <span className={styles.meta}>
                  {folder.inherit_permissions
                    ? "Inherits space permissions"
                    : "Custom permissions"}
                </span>
              </div>
              <div className={styles.rowActions}>
                {space?.role === "owner" && !folder.is_team_root && (
                  <Link
                    to={`/team-spaces/${spaceId}/folders/${folder.id}/permissions`}
                  >
                    Permissions
                  </Link>
                )}
                {canEdit && (
                  <>
                    <button
                      type="button"
                      onClick={() => void renameFolder(folder)}
                    >
                      Rename
                    </button>
                    <button
                      type="button"
                      className={styles.danger}
                      onClick={() => void deleteFolder(folder)}
                    >
                      Delete
                    </button>
                  </>
                )}
              </div>
            </li>
          ))}
          {files.map((file) => (
            <li key={file.id} className={styles.row}>
              <div>
                <strong>{file.name}</strong>
                <span className={styles.meta}>
                  {formatSize(file.size)} ·{" "}
                  {new Date(file.updated_at).toLocaleDateString()}
                </span>
              </div>
              <div className={styles.rowActions}>
                <a href={teamService.previewUrl(spaceId, file.id)}>Preview</a>
                <a href={teamService.downloadUrl(spaceId, file.id)}>Download</a>
                <Link to={`/team-spaces/${spaceId}/files/${file.id}/versions`}>
                  Versions
                </Link>
                {canEdit && (
                  <>
                    <button type="button" onClick={() => void renameFile(file)}>
                      Rename
                    </button>
                    <button
                      type="button"
                      className={styles.danger}
                      onClick={() => void deleteFile(file)}
                    >
                      Delete
                    </button>
                  </>
                )}
              </div>
            </li>
          ))}
        </ul>
      </section>
    </main>
  );
}
