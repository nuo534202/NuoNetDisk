import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { useAuth } from "../store/useAuth";
import { shareService } from "../services/shares";
import { SvgIcon } from "../components/icons";
import { ICON_PATHS } from "../components/iconPaths";
import { formatDate, getExtension, getFileType } from "../utils/fileTypes";
import type { ShareLink } from "../types";
import styles from "./SharesPage.module.css";

function isExpired(link: ShareLink): boolean {
  return link.is_expired || (!!link.expires_at && new Date(link.expires_at).getTime() <= Date.now());
}

function resourceIcon(link: ShareLink): string {
  if (link.resource_type === "folder") return ICON_PATHS.folder;
  return (
    ICON_PATHS[getFileType(getExtension(link.resource_name)) as keyof typeof ICON_PATHS] ||
    ICON_PATHS.generic
  );
}

export default function SharesPage() {
  const { user } = useAuth();
  const [shares, setShares] = useState<ShareLink[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [revokeTarget, setRevokeTarget] = useState<ShareLink | null>(null);
  const [revoking, setRevoking] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const load = useCallback(() => {
    shareService
      .list()
      .then((response) => {
        setShares(response.items);
        setError("");
      })
      .catch(() => setError("Could not load your share links."))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  async function copyLink(link: ShareLink) {
    try {
      await navigator.clipboard.writeText(shareService.pageUrl(link.token));
      setCopiedId(link.id);
      window.setTimeout(() => setCopiedId((current) => (current === link.id ? null : current)), 2000);
    } catch {
      setError("Copy failed. Open the link and copy it from the address bar.");
    }
  }

  async function handleRevoke() {
    if (!revokeTarget) return;
    setRevoking(true);
    try {
      await shareService.revoke(revokeTarget.id);
      setRevokeTarget(null);
      load();
    } catch {
      setError("Could not revoke the share link.");
    } finally {
      setRevoking(false);
    }
  }

  return (
    <div className={styles.container}>
      <header className={styles.header}>
        <span className={styles.logo}>Shares</span>
        <div className={styles.headerActions}>
          <Link to={`/${user?.user_hash}`} className={styles.linkBtn}>Back to files</Link>
        </div>
      </header>

      <div className={styles.content}>
        {loading ? (
          <div className={styles.empty}><p>Loading share links...</p></div>
        ) : error && shares.length === 0 ? (
          <div className={styles.empty}><p>{error}</p></div>
        ) : shares.length === 0 ? (
          <div className={styles.empty}>
            <div className={styles.emptyIcon}>&#128279;</div>
            <p>No share links yet</p>
            <p className={styles.emptyHint}>
              Use the share button on any file or folder to create a link.
            </p>
          </div>
        ) : (
          <>
            {error && <p className={styles.errorBanner}>{error}</p>}
            <div className={styles.gridTable}>
              <div className={styles.gridHeader}>
                <span></span>
                <span>Resource</span>
                <span>Type</span>
                <span>Status</span>
                <span>Created</span>
                <span>Expires</span>
                <span>Downloads</span>
                <span>Actions</span>
              </div>

              {shares.map((link) => {
                const expired = isExpired(link);
                const active = !link.is_revoked && !expired;
                let statusLabel = "Active";
                let statusClass = styles.statusActive;
                if (link.is_revoked) {
                  statusLabel = "Revoked";
                  statusClass = styles.statusRevoked;
                } else if (expired) {
                  statusLabel = "Expired";
                  statusClass = styles.statusExpired;
                }

                return (
                  <div key={link.id} className={styles.gridRow}>
                    <span className={styles.rowIcon}>
                      <SvgIcon path={resourceIcon(link)} />
                    </span>
                    <span className={styles.rowName} title={link.resource_name || "Deleted resource"}>
                      {link.resource_name || "Deleted resource"}
                      {link.password_protected && (
                        <span className={styles.badge} title="Password protected">
                          <SvgIcon path={ICON_PATHS.lock} size={12} />
                        </span>
                      )}
                    </span>
                    <span className={styles.rowMuted}>
                      {link.resource_type === "file" ? "File" : "Folder"}
                    </span>
                    <span className={statusClass}>{statusLabel}</span>
                    <span className={styles.rowMuted}>{formatDate(link.created_at)}</span>
                    <span className={styles.rowMuted}>
                      {link.expires_at ? formatDate(link.expires_at) : "Never"}
                    </span>
                    <span className={styles.rowMuted}>
                      {link.max_downloads
                        ? `${link.download_count} / ${link.max_downloads}`
                        : link.download_count}
                    </span>
                    <span className={styles.rowActions}>
                      <button
                        className={styles.actionBtn}
                        onClick={() => copyLink(link)}
                        title="Copy link"
                        disabled={!active}
                      >
                        <SvgIcon path={copiedId === link.id ? ICON_PATHS.check : ICON_PATHS.link} />
                      </button>
                      <a
                        className={styles.actionBtn}
                        href={shareService.pageUrl(link.token)}
                        target="_blank"
                        rel="noreferrer"
                        title="Open link"
                        aria-disabled={!active}
                        onClick={(event) => {
                          if (!active) event.preventDefault();
                        }}
                      >
                        <SvgIcon path={ICON_PATHS.share} />
                      </a>
                      <button
                        className={`${styles.actionBtn} ${styles.revokeBtn}`}
                        onClick={() => setRevokeTarget(link)}
                        title="Revoke link"
                        disabled={link.is_revoked}
                      >
                        <SvgIcon path={ICON_PATHS.delete} />
                      </button>
                    </span>
                  </div>
                );
              })}
            </div>
          </>
        )}
      </div>

      {revokeTarget && (
        <div className={styles.dialog} onClick={() => setRevokeTarget(null)}>
          <div className={styles.dialogCard} onClick={(event) => event.stopPropagation()}>
            <h2 className={styles.dialogTitle}>Revoke this link?</h2>
            <p className={styles.dialogText}>
              The link for &ldquo;{revokeTarget.resource_name || "this resource"}&rdquo; will stop working immediately.
              This cannot be undone.
            </p>
            <div className={styles.dialogActions}>
              <button className={styles.dialogCancel} onClick={() => setRevokeTarget(null)}>
                Cancel
              </button>
              <button className={styles.dialogDanger} onClick={handleRevoke} disabled={revoking}>
                {revoking ? "Revoking..." : "Revoke"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
