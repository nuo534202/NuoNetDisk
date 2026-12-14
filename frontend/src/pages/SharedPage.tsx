import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useParams } from "react-router-dom";
import { shareService } from "../services/shares";
import { SvgIcon } from "../components/icons";
import { ICON_PATHS } from "../components/iconPaths";
import {
  formatDate,
  formatSize,
  getExtension,
  getFileType,
} from "../utils/fileTypes";
import type { SharedFile, SharedResourceResponse } from "../types";
import styles from "./SharedPage.module.css";

function accessStorageKey(token: string): string {
  return `share_access_${token}`;
}

function readStoredAccess(token: string): string | null {
  try {
    return sessionStorage.getItem(accessStorageKey(token));
  } catch {
    return null;
  }
}

function storeAccess(token: string, access: string) {
  try {
    sessionStorage.setItem(accessStorageKey(token), access);
  } catch {
    // Session storage is optional; the share still works without it.
  }
}

function clearStoredAccess(token: string) {
  try {
    sessionStorage.removeItem(accessStorageKey(token));
  } catch {
    // Ignore storage errors.
  }
}

function iconForFile(file: SharedFile): string {
  return (
    ICON_PATHS[
      getFileType(getExtension(file.name)) as keyof typeof ICON_PATHS
    ] || ICON_PATHS.generic
  );
}

export default function SharedPage() {
  const { token } = useParams<{ token: string }>();
  const [access, setAccess] = useState<string | null>(() =>
    token ? readStoredAccess(token) : null,
  );
  const [currentFolderId, setCurrentFolderId] = useState<string | undefined>(
    undefined,
  );
  const [view, setView] = useState<SharedResourceResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [password, setPassword] = useState("");
  const [passwordError, setPasswordError] = useState("");
  const [unlocking, setUnlocking] = useState(false);
  const [previewFile, setPreviewFile] = useState<SharedFile | null>(null);

  const load = useCallback(
    (folderId?: string) => {
      if (!token) {
        setError("This share link is invalid.");
        setLoading(false);
        return;
      }
      shareService
        .access(token, access, folderId)
        .then((response) => {
          setView(response);
          setError("");
          if (response.requires_password && access) {
            clearStoredAccess(token);
            setAccess(null);
          }
        })
        .catch(() => {
          setView(null);
          setError(
            "This share link is not available. It may have been revoked, expired, or reached its download limit.",
          );
        })
        .finally(() => setLoading(false));
    },
    [token, access],
  );

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    load(currentFolderId);
  }, [load, currentFolderId]);

  async function handleUnlock(event: FormEvent) {
    event.preventDefault();
    if (!token || !password) return;
    setUnlocking(true);
    setPasswordError("");
    try {
      const response = await shareService.unlock(token, password);
      storeAccess(token, response.access_token);
      setAccess(response.access_token);
      setPassword("");
    } catch {
      setPasswordError("Incorrect password. Try again.");
    } finally {
      setUnlocking(false);
    }
  }

  function openFolder(folderId: string) {
    setCurrentFolderId(folderId);
  }

  const resource = view?.resource;
  const shareName = view?.share.resource_name || "Shared item";

  return (
    <div className={styles.container}>
      <header className={styles.header}>
        <span className={styles.logo}>NuoNetDisk</span>
        <span className={styles.headerBadge}>Shared with you</span>
      </header>

      <main className={styles.main}>
        {loading && !view ? (
          <div className={styles.card}>
            <h1 className={styles.title}>Loading...</h1>
            <p className={styles.subtitle}>Fetching shared resource</p>
          </div>
        ) : error ? (
          <div className={styles.card}>
            <h1 className={styles.title}>Link unavailable</h1>
            <p className={styles.error}>{error}</p>
          </div>
        ) : view?.requires_password ? (
          <div className={styles.card}>
            <div className={styles.lockIcon}>
              <SvgIcon path={ICON_PATHS.lock} size={28} />
            </div>
            <h1 className={styles.title}>This share is protected</h1>
            <p className={styles.subtitle}>
              Enter the password you received to open it.
            </p>
            <form className={styles.passwordForm} onSubmit={handleUnlock}>
              <input
                className={styles.passwordInput}
                type="password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                placeholder="Share password"
                autoFocus
                aria-label="Share password"
              />
              <button
                className={styles.primaryBtn}
                type="submit"
                disabled={unlocking || !password}
              >
                {unlocking ? "Checking..." : "Open"}
              </button>
            </form>
            {passwordError && <p className={styles.error}>{passwordError}</p>}
          </div>
        ) : resource?.type === "file" && resource.file ? (
          <div className={styles.card}>
            <div className={styles.fileShareHeader}>
              <span className={styles.fileIcon}>
                <SvgIcon path={iconForFile(resource.file)} size={24} />
              </span>
              <div className={styles.fileShareInfo}>
                <h1 className={styles.title}>{resource.file.name}</h1>
                <p className={styles.subtitle}>
                  {formatSize(resource.file.size)} · Updated{" "}
                  {formatDate(resource.file.updated_at)}
                </p>
              </div>
            </div>

            <div className={styles.filePreviewArea}>
              {resource.file.mime_type.startsWith("image/") ? (
                <img
                  className={styles.previewImage}
                  src={shareService.filePreviewUrl(
                    token!,
                    resource.file.id,
                    access,
                  )}
                  alt={resource.file.name}
                />
              ) : resource.file.mime_type.startsWith("video/") ? (
                <video
                  className={styles.previewMedia}
                  controls
                  src={shareService.filePreviewUrl(
                    token!,
                    resource.file.id,
                    access,
                  )}
                >
                  Your browser does not support video preview.
                </video>
              ) : resource.file.mime_type.startsWith("audio/") ? (
                <audio
                  className={styles.previewAudio}
                  controls
                  src={shareService.filePreviewUrl(
                    token!,
                    resource.file.id,
                    access,
                  )}
                >
                  Your browser does not support audio preview.
                </audio>
              ) : resource.file.mime_type === "application/pdf" ||
                resource.file.mime_type.startsWith("text/") ? (
                <iframe
                  className={styles.previewIframe}
                  src={shareService.filePreviewUrl(
                    token!,
                    resource.file.id,
                    access,
                  )}
                  title="File preview"
                />
              ) : null}
            </div>

            <div className={styles.fileShareActions}>
              <a
                className={styles.primaryBtn}
                href={shareService.fileDownloadUrl(
                  token!,
                  resource.file.id,
                  access,
                )}
              >
                Download file
              </a>
            </div>
          </div>
        ) : resource?.type === "folder" && resource.folder ? (
          <div className={styles.card}>
            <div className={styles.folderHeader}>
              <div className={styles.folderInfo}>
                <h1 className={styles.title}>{shareName}</h1>
                <p className={styles.subtitle}>
                  {resource.items?.length ?? 0} item
                  {(resource.items?.length ?? 0) === 1 ? "" : "s"} in this
                  folder
                </p>
              </div>
              <a
                className={styles.secondaryBtn}
                href={shareService.archiveUrl(token!, access, currentFolderId)}
              >
                Download all
              </a>
            </div>

            <div className={styles.breadcrumbs}>
              {(resource.breadcrumbs ?? []).map((crumb, index, all) => {
                const isLast = index === all.length - 1;
                return (
                  <span key={crumb.id} className={styles.crumbWrap}>
                    {index > 0 && <span className={styles.crumbSep}>/</span>}
                    {isLast ? (
                      <span className={styles.crumbCurrent}>{crumb.name}</span>
                    ) : (
                      <button
                        className={styles.crumbLink}
                        onClick={() => openFolder(crumb.id)}
                      >
                        {crumb.name}
                      </button>
                    )}
                  </span>
                );
              })}
            </div>

            <div className={styles.list}>
              {(!resource.items || resource.items.length === 0) && (
                <div className={styles.empty}>This folder is empty</div>
              )}

              {resource.items?.map((item) => {
                if (item.type === "folder" && item.folder) {
                  return (
                    <div
                      key={`folder-${item.folder.id}`}
                      className={styles.row}
                      onClick={() => openFolder(item.folder!.id)}
                    >
                      <span className={styles.rowIcon}>
                        <SvgIcon path={ICON_PATHS.folder} />
                      </span>
                      <span className={styles.rowName}>{item.folder.name}</span>
                      <span className={styles.rowMeta}>Folder</span>
                    </div>
                  );
                }
                if (!item.file) return null;
                return (
                  <div
                    key={`file-${item.file.id}`}
                    className={styles.row}
                    onClick={() => setPreviewFile(item.file!)}
                  >
                    <span className={styles.rowIcon}>
                      <SvgIcon path={iconForFile(item.file)} />
                    </span>
                    <span className={styles.rowName}>{item.file.name}</span>
                    <span className={styles.rowMeta}>
                      {formatSize(item.file.size)}
                    </span>
                    <a
                      className={styles.rowAction}
                      href={shareService.fileDownloadUrl(
                        token!,
                        item.file.id,
                        access,
                      )}
                      onClick={(event) => event.stopPropagation()}
                      title="Download"
                    >
                      <SvgIcon path={ICON_PATHS.download} />
                    </a>
                  </div>
                );
              })}
            </div>
          </div>
        ) : (
          <div className={styles.card}>
            <h1 className={styles.title}>Link unavailable</h1>
            <p className={styles.error}>
              This shared resource could not be loaded.
            </p>
          </div>
        )}
      </main>

      <footer className={styles.footer}>Shared securely with NuoNetDisk</footer>

      {previewFile && token && (
        <div className={styles.dialog} onClick={() => setPreviewFile(null)}>
          <div
            className={styles.previewCard}
            onClick={(event) => event.stopPropagation()}
          >
            <div className={styles.previewHeader}>
              <div>
                <h2 className={styles.previewTitle}>{previewFile.name}</h2>
                <span className={styles.previewMeta}>
                  {formatSize(previewFile.size)}
                </span>
              </div>
              <a
                className={styles.iconBtn}
                href={shareService.fileDownloadUrl(
                  token,
                  previewFile.id,
                  access,
                )}
                title="Download"
              >
                <SvgIcon path={ICON_PATHS.download} />
              </a>
            </div>

            <div className={styles.previewBody}>
              {previewFile.mime_type.startsWith("image/") ? (
                <img
                  className={styles.previewImage}
                  src={shareService.filePreviewUrl(
                    token,
                    previewFile.id,
                    access,
                  )}
                  alt={previewFile.name}
                />
              ) : previewFile.mime_type.startsWith("video/") ? (
                <video
                  className={styles.previewMedia}
                  controls
                  src={shareService.filePreviewUrl(
                    token,
                    previewFile.id,
                    access,
                  )}
                >
                  Your browser does not support video preview.
                </video>
              ) : previewFile.mime_type.startsWith("audio/") ? (
                <audio
                  className={styles.previewAudio}
                  controls
                  src={shareService.filePreviewUrl(
                    token,
                    previewFile.id,
                    access,
                  )}
                >
                  Your browser does not support audio preview.
                </audio>
              ) : previewFile.mime_type === "application/pdf" ||
                previewFile.mime_type.startsWith("text/") ? (
                <iframe
                  className={styles.previewIframe}
                  src={shareService.filePreviewUrl(
                    token,
                    previewFile.id,
                    access,
                  )}
                  title="File preview"
                />
              ) : (
                <p className={styles.previewUnsupported}>
                  Preview is not available for this file type.
                </p>
              )}
            </div>

            <div className={styles.previewActions}>
              <button
                className={styles.secondaryBtn}
                onClick={() => setPreviewFile(null)}
              >
                Close
              </button>
              <a
                className={styles.primaryBtn}
                href={shareService.fileDownloadUrl(
                  token,
                  previewFile.id,
                  access,
                )}
              >
                Download
              </a>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
