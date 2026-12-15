import { useCallback, useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import ListPagination from "../components/ListPagination";
import { usePagedList } from "../hooks/usePagedList";
import { teamService } from "../services/team";
import { errorMessage } from "../utils/errorMessage";
import styles from "./TeamPages.module.css";

export default function TeamSpacesPage() {
  const navigate = useNavigate();
  const load = useCallback(
    (offset: number, limit: number) => teamService.spaces(offset, limit),
    [],
  );
  const list = usePagedList(load);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState("");

  async function createSpace(event: FormEvent) {
    event.preventDefault();
    setCreating(true);
    setError("");
    try {
      const space = await teamService.createSpace(name, description);
      setName("");
      setDescription("");
      list.reloadFirst();
      navigate(`/team-spaces/${space.id}`);
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setCreating(false);
    }
  }

  return (
    <main className={styles.page}>
      <header className={styles.header}>
        <div>
          <p className={styles.eyebrow}>Collaboration</p>
          <h1>Team spaces</h1>
        </div>
        <Link to="/" className={styles.back}>
          Back to files
        </Link>
      </header>

      <section className={styles.panel}>
        <h2>Create a space</h2>
        <form className={styles.inlineForm} onSubmit={createSpace}>
          <label>
            Name
            <input
              value={name}
              onChange={(event) => setName(event.target.value)}
              required
              maxLength={200}
            />
          </label>
          <label>
            Description
            <textarea
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              maxLength={1000}
              rows={3}
            />
          </label>
          <button type="submit" disabled={creating}>
            {creating ? "Creating..." : "Create team space"}
          </button>
        </form>
      </section>

      <section className={styles.section}>
        <h2>Your spaces</h2>
        {list.loading && <p role="status">Loading...</p>}
        {(list.error || error) && (
          <p className={styles.error} role="alert">
            {error || list.error}
          </p>
        )}
        {list.page?.items.length === 0 && (
          <p className={styles.empty}>
            Create a team space to share folders with other accounts.
          </p>
        )}
        <ul className={styles.cardList}>
          {list.page?.items.map((space) => (
            <li key={space.id} className={styles.card}>
              <div>
                <Link
                  to={`/team-spaces/${space.id}`}
                  className={styles.cardTitle}
                >
                  {space.name}
                </Link>
                <p className={styles.meta}>
                  {space.description || "No description"}
                </p>
                <span className={styles.badge}>{space.role}</span>
              </div>
              <div className={styles.cardActions}>
                <Link to={`/team-spaces/${space.id}/members`}>Members</Link>
                {space.role === "owner" && (
                  <button
                    type="button"
                    className={styles.danger}
                    onClick={async () => {
                      if (
                        !window.confirm(
                          `Delete team space "${space.name}"? Its files will move to the owner's recycle bin.`,
                        )
                      )
                        return;
                      try {
                        await teamService.deleteSpace(space.id);
                        if (
                          list.page?.items.length === 1 &&
                          list.pageNumber > 1
                        )
                          list.previous();
                        else list.reload();
                      } catch (failure) {
                        setError(errorMessage(failure));
                      }
                    }}
                  >
                    Delete
                  </button>
                )}
              </div>
            </li>
          ))}
        </ul>
        {list.page && <ListPagination {...list} hasMore={list.page.has_more} />}
      </section>
    </main>
  );
}
