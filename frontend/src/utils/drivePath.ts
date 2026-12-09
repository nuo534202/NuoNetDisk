import type { DriveShortcut } from "../types";

export function shortcutPath(userHash: string, item: DriveShortcut) {
  const folders = item.location ? item.location.split("/") : [];
  if (item.resource_type === "folder") folders.push(item.name);
  const path = [userHash, ...folders].map(encodeURIComponent).join("/");
  return item.resource_type === "folder" ? `/${path}` : `/${path}?preview=${encodeURIComponent(item.id)}`;
}
