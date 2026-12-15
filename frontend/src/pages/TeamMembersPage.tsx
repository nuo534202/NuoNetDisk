import { useEffect, useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { teamService } from "../services/team";
import { useAuth } from "../store/useAuth";
import type { TeamMember, TeamSpace } from "../types";
import { errorMessage } from "../utils/errorMessage";
import styles from "./TeamPages.module.css";

export default function TeamMembersPage() {
  const { spaceId = "" } = useParams();
  const navigate = useNavigate();
  const { user } = useAuth();
  const [space, setSpace] = useState<TeamSpace | null>(null);
  const [members, setMembers] = useState<TeamMember[]>([]);
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<"editor" | "viewer">("viewer");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let active = true;
    Promise.all([
      teamService.getSpace(spaceId),
      teamService.members(spaceId, 0, 100),
    ]).then(
      ([spaceResult, memberResult]) => {
        if (!active) return;
        setSpace(spaceResult);
        setMembers(memberResult.items);
      },
      (failure) => {
        if (active) setError(errorMessage(failure));
      },
    );
    return () => {
      active = false;
    };
  }, [spaceId]);

  async function addMember(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const member = await teamService.addMember(spaceId, email, role);
      setMembers((current) =>
        [...current, member].sort((a, b) => a.email.localeCompare(b.email)),
      );
      setEmail("");
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setBusy(false);
    }
  }

  async function changeRole(member: TeamMember, nextRole: "editor" | "viewer") {
    setError("");
    try {
      const updated = await teamService.updateMember(
        spaceId,
        member.user_id,
        nextRole,
      );
      setMembers((current) =>
        current.map((item) =>
          item.user_id === member.user_id ? updated : item,
        ),
      );
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  async function removeMember(member: TeamMember) {
    if (!window.confirm(`Remove ${member.email} from this team space?`)) return;
    setError("");
    try {
      await teamService.removeMember(spaceId, member.user_id);
      setMembers((current) =>
        current.filter((item) => item.user_id !== member.user_id),
      );
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  async function leave() {
    if (!window.confirm("Leave this team space?")) return;
    setError("");
    try {
      await teamService.leave(spaceId);
      navigate("/team-spaces");
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  return (
    <main className={styles.page}>
      <header className={styles.header}>
        <div>
          <p className={styles.eyebrow}>{space?.name ?? "Team space"}</p>
          <h1>Members</h1>
        </div>
        <div className={styles.headerActions}>
          <Link to={`/team-spaces/${spaceId}`} className={styles.back}>
            Back to space
          </Link>
          {space && space.role !== "owner" && (
            <button type="button" onClick={() => void leave()}>
              Leave
            </button>
          )}
        </div>
      </header>

      {space?.role === "owner" && (
        <section className={styles.panel}>
          <h2>Add a member</h2>
          <form className={styles.inlineForm} onSubmit={addMember}>
            <label>
              Email
              <input
                type="email"
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                required
              />
            </label>
            <label>
              Role
              <select
                value={role}
                onChange={(event) =>
                  setRole(event.target.value as "editor" | "viewer")
                }
              >
                <option value="viewer">Viewer</option>
                <option value="editor">Editor</option>
              </select>
            </label>
            <button type="submit" disabled={busy}>
              {busy ? "Adding..." : "Add member"}
            </button>
          </form>
        </section>
      )}

      <section className={styles.section}>
        {error && (
          <p className={styles.error} role="alert">
            {error}
          </p>
        )}
        <ul className={styles.rowList}>
          {members.map((member) => (
            <li key={member.user_id} className={styles.row}>
              <div>
                <strong>{member.email}</strong>
                <span className={styles.meta}>
                  {member.display_name} · {member.role}
                </span>
              </div>
              <div className={styles.rowActions}>
                {space?.role === "owner" && !member.is_owner && (
                  <select
                    value={member.role}
                    aria-label={`Role for ${member.email}`}
                    onChange={(event) =>
                      void changeRole(
                        member,
                        event.target.value as "editor" | "viewer",
                      )
                    }
                  >
                    <option value="viewer">Viewer</option>
                    <option value="editor">Editor</option>
                  </select>
                )}
                {space?.role === "owner" && !member.is_owner && (
                  <button
                    type="button"
                    className={styles.danger}
                    onClick={() => void removeMember(member)}
                  >
                    Remove
                  </button>
                )}
                {member.user_id === user?.id && space?.role !== "owner" && (
                  <button type="button" onClick={() => void leave()}>
                    Leave
                  </button>
                )}
              </div>
            </li>
          ))}
        </ul>
      </section>
    </main>
  );
}
