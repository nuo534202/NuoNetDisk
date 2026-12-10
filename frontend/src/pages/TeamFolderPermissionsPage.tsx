import { useEffect, useState, type FormEvent } from "react";
import { Link, useParams } from "react-router-dom";
import { teamService, type TeamFolderPermissionInput } from "../services/team";
import type { TeamMember, TeamSpace } from "../types";
import { errorMessage } from "../utils/errorMessage";
import styles from "./TeamPages.module.css";

export default function TeamFolderPermissionsPage() {
  const { spaceId = "", folderId = "" } = useParams();
  const [space, setSpace] = useState<TeamSpace | null>(null);
  const [members, setMembers] = useState<TeamMember[]>([]);
  const [inherit, setInherit] = useState(true);
  const [selected, setSelected] = useState<TeamFolderPermissionInput[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    Promise.all([
      teamService.getSpace(spaceId),
      teamService.members(spaceId, 0, 100),
      teamService.folderPermissions(spaceId, folderId),
    ])
      .then(
        ([spaceResult, memberResult, permissions]) => {
          if (!active) return;
          setSpace(spaceResult);
          setMembers(memberResult.items.filter((member) => !member.is_owner));
          setInherit(permissions.inherit_permissions);
          setSelected(permissions.members);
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
  }, [spaceId, folderId]);

  function isSelected(userId: string) {
    return selected.some((member) => member.user_id === userId);
  }

  function toggle(userId: string) {
    setSelected((current) => {
      const existing = current.find((member) => member.user_id === userId);
      if (existing)
        return current.filter((member) => member.user_id !== userId);
      const member = members.find((item) => item.user_id === userId);
      return [
        ...current,
        {
          user_id: userId,
          role: member?.role === "editor" ? "editor" : "viewer",
        },
      ];
    });
  }

  function changeRole(userId: string, role: "editor" | "viewer") {
    setSelected((current) =>
      current.map((member) =>
        member.user_id === userId ? { ...member, role } : member,
      ),
    );
  }

  async function save(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError("");
    try {
      await teamService.setFolderPermissions(
        spaceId,
        folderId,
        inherit,
        selected,
      );
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setSaving(false);
    }
  }

  if (loading)
    return (
      <main className={styles.page}>
        <p role="status">Loading...</p>
      </main>
    );

  return (
    <main className={styles.page}>
      <header className={styles.header}>
        <div>
          <p className={styles.eyebrow}>{space?.name ?? "Team space"}</p>
          <h1>Folder permissions</h1>
        </div>
        <Link to={`/team-spaces/${spaceId}`} className={styles.back}>
          Back to space
        </Link>
      </header>

      <form className={styles.panel} onSubmit={save}>
        <h2>Inheritance</h2>
        <label className={styles.permissionLabel}>
          <input
            type="checkbox"
            checked={inherit}
            onChange={(event) => {
              setInherit(event.target.checked);
              if (event.target.checked) setSelected([]);
            }}
          />
          Inherit permissions from the team space
        </label>

        {!inherit && (
          <>
            <h2>Folder members</h2>
            {members.length === 0 && (
              <p className={styles.empty}>
                Add team members before setting folder overrides.
              </p>
            )}
            <ul className={styles.rowList}>
              {members.map((member) => (
                <li key={member.user_id} className={styles.row}>
                  <div>
                    <strong>{member.email}</strong>
                    <span className={styles.meta}>{member.display_name}</span>
                  </div>
                  <div className={styles.rowActions}>
                    <label className={styles.permissionLabel}>
                      <input
                        type="checkbox"
                        checked={isSelected(member.user_id)}
                        onChange={() => toggle(member.user_id)}
                        aria-label={`Allow ${member.email}`}
                      />
                      Allow
                    </label>
                    {isSelected(member.user_id) && (
                      <select
                        value={
                          selected.find(
                            (item) => item.user_id === member.user_id,
                          )?.role ?? "viewer"
                        }
                        aria-label={`Role for ${member.email}`}
                        onChange={(event) =>
                          changeRole(
                            member.user_id,
                            event.target.value as "editor" | "viewer",
                          )
                        }
                      >
                        <option value="viewer">Viewer</option>
                        <option value="editor">Editor</option>
                      </select>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          </>
        )}

        {error && (
          <p className={styles.error} role="alert">
            {error}
          </p>
        )}
        <button type="submit" disabled={saving}>
          {saving ? "Saving..." : "Save permissions"}
        </button>
      </form>
    </main>
  );
}
