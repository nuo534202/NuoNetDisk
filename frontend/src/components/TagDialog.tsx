import { useEffect, useState, type FormEvent } from "react";
import { tagService } from "../services/tags";
import type { Tag, TagColor } from "../types";
import { errorMessage } from "../utils/errorMessage";
import { SvgIcon } from "./icons";
import { ICON_PATHS } from "./iconPaths";
import styles from "./TagDialog.module.css";

const COLORS: TagColor[] = ["gray", "blue", "green", "yellow", "orange", "red", "purple", "pink"];

interface TagDialogProps {
  target: { type: "file" | "folder"; id: string; name: string };
  onClose: () => void;
}

export default function TagDialog({ target, onClose }: TagDialogProps) {
  const [tags, setTags] = useState<Tag[]>([]);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [name, setName] = useState("");
  const [color, setColor] = useState<TagColor>("blue");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    Promise.all([
      tagService.list(),
      target.type === "file" ? tagService.fileTags(target.id) : tagService.folderTags(target.id),
    ]).then(
      ([all, assigned]) => {
        if (!active) return;
        setTags(all.items);
        setSelected(new Set(assigned.items.map(tag => tag.id)));
      },
      failure => { if (active) setError(errorMessage(failure)); }
    ).finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [target.id, target.type]);

  function toggle(tagId: string) {
    setSelected(current => {
      const next = new Set(current);
      if (next.has(tagId)) next.delete(tagId);
      else next.add(tagId);
      return next;
    });
  }

  async function createTag(event: FormEvent) {
    event.preventDefault();
    setError("");
    try {
      const created = await tagService.create(name, color);
      setTags(current => [...current, created].sort((a, b) => a.name.localeCompare(b.name)));
      setSelected(current => new Set([...current, created.id]));
      setName("");
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  async function deleteTag(tag: Tag) {
    if (!window.confirm(`Delete tag "${tag.name}" from all files and folders?`)) return;
    setError("");
    try {
      await tagService.delete(tag.id);
      setTags(current => current.filter(item => item.id !== tag.id));
      setSelected(current => {
        const next = new Set(current);
        next.delete(tag.id);
        return next;
      });
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }

  async function save() {
    setSaving(true);
    setError("");
    try {
      const ids = Array.from(selected);
      if (target.type === "file") await tagService.setFileTags(target.id, ids);
      else await tagService.setFolderTags(target.id, ids);
      onClose();
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className={styles.overlay} onClick={onClose}>
      <div className={styles.dialog} onClick={event => event.stopPropagation()} role="dialog" aria-modal="true" aria-labelledby="tag-dialog-title">
        <div className={styles.header}>
          <div>
            <h2 id="tag-dialog-title">Tags</h2>
            <p>{target.name}</p>
          </div>
          <button type="button" className={styles.iconBtn} onClick={onClose} aria-label="Close tags dialog">
            <SvgIcon path={ICON_PATHS.close} size={16} />
          </button>
        </div>

        {loading ? (
          <p className={styles.muted}>Loading tags...</p>
        ) : (
          <div className={styles.list}>
            {tags.length === 0 && <p className={styles.muted}>No tags yet. Create one below.</p>}
            {tags.map(tag => (
              <div key={tag.id} className={styles.tagRow}>
                <label>
                  <input type="checkbox" checked={selected.has(tag.id)} onChange={() => toggle(tag.id)} />
                  <span className={`${styles.dot} ${styles[tag.color] ?? styles.blue}`} />
                  <span>{tag.name}</span>
                </label>
                <button type="button" className={styles.removeBtn} onClick={() => void deleteTag(tag)} aria-label={`Delete tag ${tag.name}`}>
                  Remove
                </button>
              </div>
            ))}
          </div>
        )}

        <form className={styles.createForm} onSubmit={createTag}>
          <input value={name} onChange={event => setName(event.target.value)} placeholder="New tag name" aria-label="New tag name" maxLength={60} required />
          <select value={color} onChange={event => setColor(event.target.value as TagColor)} aria-label="Tag color">
            {COLORS.map(option => <option key={option} value={option}>{option}</option>)}
          </select>
          <button type="submit">Add tag</button>
        </form>

        {error && <p className={styles.error} role="alert">{error}</p>}

        <div className={styles.actions}>
          <button type="button" onClick={onClose}>Cancel</button>
          <button type="button" className={styles.primary} onClick={() => void save()} disabled={saving}>
            {saving ? "Saving..." : "Save tags"}
          </button>
        </div>
      </div>
    </div>
  );
}
