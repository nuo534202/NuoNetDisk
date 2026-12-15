import { useEffect, useState, type FormEvent } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { teamService } from "../services/team";
import type { ShareLink, TeamSpace } from "../types";
import { errorMessage } from "../utils/errorMessage";
import { formatDate } from "../utils/fileTypes";
import styles from "./TeamPages.module.css";

const DAY_MS = 24 * 60 * 60 * 1000;

function statusLabel(link: ShareLink): string {
  if (link.is_revoked) return "Revoked";
  if (link.is_expired) return "Expired";
  return "Active";
}

export default function TeamSharesPage() {
  const { spaceId = "" } = useParams();
  const [searchParams] = useSearchParams();
  const resourceType = searchParams.get("file") ? "file" : "folder";
  const resourceId = searchParams.get("file") ?? searchParams.get("folder") ?? "";
  const resourceName = searchParams.get("name") ?? "Selected team resource";
  const [space, setSpace] = useState<TeamSpace | null>(null);
  const [shares, setShares] = useState<ShareLink[]>([]);
  const [expiry, setExpiry] = useState("7d");
  const [password, setPassword] = useState("");
  const [maxDownloads, setMaxDownloads] = useState("");
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    let active = true;
    Promise.all([teamService.getSpace(spaceId), teamService.shares(spaceId)]).then(
      ([spaceResult, shareResult]) => {
        if (!active) return;
        setSpace(spaceResult);
        setShares(shareResult.items);
      },
      failure => { if (active) setError(errorMessage(failure)); }
    );
    return () => { active = false; };
  }, [spaceId]);

  async function reload() {
    const result = await teamService.shares(spaceId);
    setShares(result.items);
  }

  async function createShare(event: FormEvent) {
    event.preventDefault();
    if (!resourceId) {
      setError("Open a team file or folder and choose Share to select a resource.");
      return;
    }
    setCreating(true);
    setError("");
    setNotice("");
    try {
      const days = Number(expiry);
      const max = maxDownloads.trim() ? Number(maxDownloads) : null;
      if (max !== null && (!Number.isInteger(max) || max < 1)) {
        throw { error: { code: "INVALID_INPUT", message: "Download limit must be a positive whole number." } };
      }
      const link = await teamService.createShare(spaceId, {
        resource_type: resourceType,
        resource_id: resourceId,
        permission: "read",
        expires_at: expiry === "never" ? null : new Date(Date.now() + Number(days) * DAY_MS).toISOString(),
        password: password || undefined,
        max_downloads: max,
      });
      setNotice(`Created a share link for "${resourceName}".`);
      setPassword("");
      setMaxDownloads("");
      await reload();
      await navigator.clipboard.writeText(`${window.location.origin}/s/${link.token}`).catch(() => undefined);
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setCreating(false);
    }
  }

  async function revoke(link: ShareLink) {
    if (!window.confirm(`Revoke the share link for "${link.resource_name || "this resource"}"?`)) return;
    setError("");
    setNotice("");
    try {
      await teamService.revokeShare(spaceId, link.id);
      await reload();
      setNotice("Share link revoked.");
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  return (
    <main className={styles.page}>
      <header className={styles.header}>
        <div>
          <p className={styles.eyebrow}>{space?.name ?? "Team space"}</p>
          <h1>Team shares</h1>
        </div>
        <div className={styles.headerActions}>
          <Link to={`/team-spaces/${spaceId}`} className={styles.back}>Back to space</Link>
        </div>
      </header>

      {resourceId && space?.role === "owner" && (
        <section className={styles.panel}>
          <h2>Share {resourceName}</h2>
          <form className={styles.inlineForm} onSubmit={createShare}>
            <label>
              Expires in
              <select value={expiry} onChange={event => setExpiry(event.target.value)}>
                <option value="1">1 day</option>
                <option value="7">7 days</option>
                <option value="30">30 days</option>
                <option value="never">Never</option>
              </select>
            </label>
            <label>
              Optional password
              <input type="password" value={password} onChange={event => setPassword(event.target.value)} maxLength={128} />
            </label>
            <label>
              Download limit
              <input type="number" min="1" value={maxDownloads} onChange={event => setMaxDownloads(event.target.value)} placeholder="Unlimited" />
            </label>
            <button type="submit" disabled={creating}>{creating ? "Creating..." : "Create read-only share"}</button>
          </form>
        </section>
      )}

      <section className={styles.section}>
        {error && <p className={styles.error} role="alert">{error}</p>}
        {notice && <p role="status">{notice}</p>}
        {shares.length === 0 && <p className={styles.empty}>No team share links yet.</p>}
        <ul className={styles.rowList}>
          {shares.map(link => (
            <li key={link.id} className={styles.row}>
              <div>
                <strong>{link.resource_name || "Deleted resource"}</strong>
                <span className={styles.meta}>
                  {link.resource_type} · {statusLabel(link)} · {link.download_count}
                  {link.max_downloads ? `/${link.max_downloads}` : ""} downloads · created {formatDate(link.created_at)}
                </span>
                <code>{`${window.location.origin}/s/${link.token}`}</code>
              </div>
              <div className={styles.rowActions}>
                <a href={`/s/${link.token}`} target="_blank" rel="noreferrer">Open</a>
                {space?.role === "owner" && !link.is_revoked && (
                  <button type="button" className={styles.danger} onClick={() => void revoke(link)}>Revoke</button>
                )}
              </div>
            </li>
          ))}
        </ul>
      </section>
    </main>
  );
}
