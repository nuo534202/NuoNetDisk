import { Link } from "react-router-dom";
import ListPagination from "../components/ListPagination";
import styles from "../components/DrivePage.module.css";
import { usePagedList } from "../hooks/usePagedList";
import { driveService } from "../services/drive";
import { useAuth } from "../store/useAuth";

const actionLabels: Record<string, string> = {
  upload: "Uploaded",
  download: "Downloaded",
  preview: "Previewed",
  move: "Moved",
  rename: "Renamed",
  create: "Created",
  delete: "Moved to recycle bin",
  restore: "Restored from recycle bin",
  purge: "Permanently deleted",
  share: "Created a share link",
  revoke: "Revoked a share link",
  archive: "Downloaded as ZIP",
  version_upload: "Uploaded a version",
  version_download: "Downloaded a version",
  version_restore: "Restored a version",
  space_create: "Created a team space",
  space_update: "Updated a team space",
  space_delete: "Deleted a team space",
  member_add: "Added a team member",
  member_update: "Changed a team member role",
  member_remove: "Removed a team member",
  team_folder_permissions: "Changed team folder permissions",
  team_upload: "Uploaded to a team space",
  team_download: "Downloaded from a team space",
  team_preview: "Previewed in a team space",
  team_version_download: "Downloaded a team file version",
  team_restore: "Restored a team item",
  team_purge: "Permanently deleted a team item",
};

export default function ActivityPage({ admin }: { admin?: boolean }) {
  const { user } = useAuth();
  const list = usePagedList(
    admin ? driveService.adminActivity : driveService.activity,
  );
  const back = admin ? "/admin" : `/${user?.user_hash ?? ""}`;

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <Link to={back}>{admin ? "Back to admin panel" : "Back to files"}</Link>
      </header>
      <main className={styles.content}>
        <h1>{admin ? "Account activity" : "My activity"}</h1>
        {list.loading && <p role="status">Loading…</p>}
        {list.error && (
          <p className={styles.error} role="alert">
            {list.error}
          </p>
        )}
        {list.page?.items.length === 0 && (
          <p className={styles.meta}>No activity yet.</p>
        )}
        {!!list.page?.items.length && (
          <ul className={styles.rowList}>
            {list.page.items.map((event) => (
              <li className={styles.row} key={event.id}>
                <div className={styles.rowTitle}>
                  <strong>{actionLabels[event.action] ?? event.action}</strong>
                  {event.via_share && (
                    <span className={styles.meta}>Via share link</span>
                  )}
                  <span className={styles.meta}>
                    {admin
                      ? event.owner_email
                      : event.resource_name || event.resource_type}
                  </span>
                </div>
                <time className={styles.meta} dateTime={event.recorded_at}>
                  {new Date(event.recorded_at).toLocaleString()}
                </time>
              </li>
            ))}
          </ul>
        )}
        {list.page && <ListPagination {...list} hasMore={list.page.has_more} />}
      </main>
    </div>
  );
}
