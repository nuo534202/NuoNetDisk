import { useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import styles from "../components/DrivePage.module.css";
import { authService } from "../services/auth";
import { useAuth } from "../store/useAuth";
import type { LoginSession } from "../types";
import { errorMessage } from "../utils/errorMessage";

export default function SecurityPage() {
  const { user, endSession } = useAuth();
  const [sessions, setSessions] = useState<LoginSession[]>();
  const [sessionError, setSessionError] = useState("");
  const [passwordError, setPasswordError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let active = true;
    authService.sessions().then(
      result => { if (active) setSessions(result); },
      error => { if (active) setSessionError(errorMessage(error)); },
    );
    return () => { active = false; };
  }, []);

  async function changePassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPasswordError("");
    const form = new FormData(event.currentTarget);
    const current = String(form.get("current"));
    const next = String(form.get("next"));
    if (next !== form.get("confirm")) {
      setPasswordError("The new passwords do not match.");
      return;
    }
    if (next === current || new TextEncoder().encode(next).length > 72) {
      setPasswordError("Choose a different password with at most 72 UTF-8 bytes.");
      return;
    }
    setBusy(true);
    try {
      await authService.changePassword(current, next);
      endSession();
    } catch (error) {
      setPasswordError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }

  async function revoke(session?: LoginSession) {
    const question = session ? "Sign this device out?" : "Sign out of all devices, including this one?";
    if (!window.confirm(question)) return;
    setBusy(true);
    setSessionError("");
    try {
      if (session) {
        await authService.revokeSession(session.id);
        if (session.is_current) endSession();
        else setSessions(items => items?.filter(item => item.id !== session.id));
      } else {
        await authService.revokeAllSessions();
        endSession();
      }
    } catch (error) {
      setSessionError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className={styles.page}>
      <header className={styles.header}><Link to="/profile">Back to profile</Link></header>
      <main className={styles.content}>
        <h1>Account security</h1>
        <section className={styles.section} aria-labelledby="password-heading">
          <h2 id="password-heading">Change password</h2>
          {user?.is_super_admin ? (
            <p className={styles.meta}>The server configuration manages this account’s password.</p>
          ) : (
            <>
              <p className={styles.meta}>Changing your password signs out all devices.</p>
              <form className={styles.form} onSubmit={changePassword}>
                <label className={styles.field}>
                  Current password
                  <input name="current" type="password" autoComplete="current-password" required />
                </label>
                <label className={styles.field}>
                  New password
                  <input name="next" type="password" autoComplete="new-password" minLength={8} required />
                </label>
                <label className={styles.field}>
                  Confirm new password
                  <input name="confirm" type="password" autoComplete="new-password" minLength={8} required />
                </label>
                <button type="submit" className={styles.primary} disabled={busy}>Change password</button>
              </form>
              {passwordError && <p role="alert" className={styles.error}>{passwordError}</p>}
            </>
          )}
        </section>
        <section className={styles.section} aria-labelledby="sessions-heading">
          <h2 id="sessions-heading">Active sessions</h2>
          {!sessions && !sessionError && <p role="status">Loading…</p>}
          {sessionError && <p role="alert" className={styles.error}>{sessionError}</p>}
          {!!sessions?.length && (
            <ul className={styles.rowList}>
              {sessions.map(session => (
                <li className={styles.row} key={session.id}>
                  <div>
                    <strong>{session.device}{session.is_current ? " · This device" : ""}</strong>
                    <span className={styles.meta}>Signed in {new Date(session.created_at).toLocaleString()}</span>
                    <span className={styles.meta}>Last refreshed {new Date(session.last_refreshed_at).toLocaleString()}</span>
                  </div>
                  <button type="button" disabled={busy} onClick={() => void revoke(session)}>Sign out device</button>
                </li>
              ))}
            </ul>
          )}
          <div className={styles.form}>
            <button type="button" disabled={busy} onClick={() => void revoke()}>Sign out all devices</button>
          </div>
        </section>
      </main>
    </div>
  );
}
