import { useEffect, useState } from "react";
import styles from "./PWAInstallPrompt.module.css";

interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: "accepted" | "dismissed" }>;
}

export default function PWAInstallPrompt() {
  const [installEvent, setInstallEvent] =
    useState<BeforeInstallPromptEvent | null>(null);

  useEffect(() => {
    function handlePrompt(event: Event) {
      event.preventDefault();
      setInstallEvent(event as BeforeInstallPromptEvent);
    }
    window.addEventListener("beforeinstallprompt", handlePrompt);
    return () =>
      window.removeEventListener("beforeinstallprompt", handlePrompt);
  }, []);

  if (!installEvent) return null;

  async function install() {
    const event = installEvent;
    if (!event) return;
    await event.prompt();
    await event.userChoice;
    setInstallEvent(null);
  }

  return (
    <aside className={styles.banner} aria-label="Install NuoNetDisk">
      <span>Install NuoNetDisk for faster mobile access.</span>
      <div>
        <button type="button" onClick={() => void install()}>
          Install
        </button>
        <button
          type="button"
          className={styles.dismiss}
          onClick={() => setInstallEvent(null)}
        >
          Not now
        </button>
      </div>
    </aside>
  );
}
