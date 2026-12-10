import { Link } from "react-router-dom";
import styles from "./OfflinePage.module.css";

export default function OfflinePage() {
  return (
    <main className={styles.page}>
      <div className={styles.card}>
        <h1>You are offline</h1>
        <p>
          NuoNetDisk cached its app shell, but drive content and API actions
          need an internet connection.
        </p>
        <Link to="/">Try again</Link>
      </div>
    </main>
  );
}
