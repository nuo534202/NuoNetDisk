export interface User {
  id: string;
  email: string;
  display_name: string;
  avatar_url: string;
  bio: string;
  gender: string;
  user_hash: string;
  is_admin: boolean;
  is_super_admin: boolean;
  created_at: string;
  updated_at: string;
}

export interface File {
  is_favorite: boolean;
  id: string;
  user_id: string;
  name: string;
  size: number;
  mime_type: string;
  sha256_hash: string;
  parent_folder_id: string | null;
  is_deleted: boolean;
  version: number;
  created_at: string;
  updated_at: string;
  deleted_at: string | null;
  expires_at: string | null;
}

export interface AncestorFolder {
  id: string;
  name: string;
}

export interface Folder {
  is_favorite: boolean;
  id: string;
  user_id: string;
  name: string;
  parent_folder_id: string | null;
  is_deleted: boolean;
  version: number;
  created_at: string;
  updated_at: string;
  deleted_at: string | null;
  expires_at: string | null;
}

export interface ShareLink {
  id: string;
  user_id: string;
  resource_type: "file" | "folder";
  resource_id: string;
  resource_name: string;
  token: string;
  permission: "read" | "write";
  password_protected: boolean;
  max_downloads: number | null;
  download_count: number;
  expires_at: string | null;
  is_revoked: boolean;
  is_expired: boolean;
  created_at: string;
}

export interface SharedShareInfo {
  token: string;
  resource_type: "file" | "folder";
  resource_name?: string;
  permission: "read" | "write";
  expires_at?: string | null;
  password_protected: boolean;
}

export interface SharedFile {
  id: string;
  name: string;
  size: number;
  mime_type: string;
  parent_folder_id: string | null;
  created_at: string;
  updated_at: string;
}

export interface SharedFolder {
  id: string;
  name: string;
  parent_folder_id: string | null;
  created_at: string;
  updated_at: string;
}

export interface SharedItem {
  type: "file" | "folder";
  file?: SharedFile;
  folder?: SharedFolder;
}

export interface SharedResource {
  type: "file" | "folder";
  file?: SharedFile;
  folder?: SharedFolder;
  breadcrumbs?: AncestorFolder[];
  items?: SharedItem[];
}

export interface SharedResourceResponse {
  share: SharedShareInfo;
  requires_password: boolean;
  resource?: SharedResource;
}

export interface UnlockShareResponse {
  access_token: string;
  expires_in: number;
}

export interface SearchResultItem {
  type: "file" | "folder";
  id: string;
  space_id?: string;
  name: string;
  size: number | null;
  mime_type?: string;
  parent_folder_id: string | null;
  location: string;
  created_at: string;
  updated_at: string;
}

export type SearchResponse = PaginatedResponse<SearchResultItem>;

export type BatchItemType = "file" | "folder";

export interface BatchItem {
  type: BatchItemType;
  id: string;
}

export interface BatchFailure {
  type: BatchItemType;
  id: string;
  code: string;
}

export interface BatchResult {
  succeeded: number;
  failed: BatchFailure[];
}

export interface PaginatedResponse<T> {
  items: T[];
  total: number;
  offset: number;
  limit: number;
  has_more: boolean;
}

export interface ErrorResponse {
  error: {
    code: string;
    message: string;
  };
}

export interface AuthTokenResponse {
  access_token: string;
  refresh_token: string;
  expires_in: number;
}

export interface DashboardData {
  project_info: {
    name: string;
    version: string;
    uptime: string;
    go_version: string;
  };
  services: {
    database: boolean;
    object_storage: boolean;
    backend: boolean;
  };
  system: {
    num_goroutine: number;
    allocated_mb: number;
    total_allocated_mb: number;
    sys_mb: number;
    num_gc: number;
  };
  stats: {
    total_users: number;
    total_files: number;
    total_folders: number;
    total_storage_bytes: number;
    active_shares: number;
    recycle_bin_count: number;
  };
}

export interface AdminUser {
  id: string;
  email: string;
  display_name: string;
  avatar_url: string;
  bio: string;
  gender: string;
  is_admin: boolean;
  is_super_admin: boolean;
  created_at: string;
  updated_at: string;
}

export interface StorageUsage {
  used_bytes: number;
  active_bytes: number;
  history_bytes: number;
  trash_bytes: number;
  pending_bytes: number;
  quota_bytes: number | null;
}

export interface FileVersion {
  number: number;
  size: number;
  mime_type: string;
  sha256_hash: string;
  created_at: string;
  is_current: boolean;
}

export type MediaType = "image" | "video" | "audio";

export interface UploadRequest {
  id: string;
  title: string;
  description: string;
  token: string;
  destination_folder_id: string | null;
  requires_password: boolean;
  expires_at: string | null;
  max_uses: number | null;
  use_count: number;
  remaining_uses: number | null;
  max_file_size: number;
  is_revoked: boolean;
  created_at: string;
  updated_at: string;
}

export interface PublicUploadRequest {
  title: string;
  description: string;
  requires_password: boolean;
  expires_at: string | null;
  remaining_uses: number | null;
  max_file_size: number;
}

export interface DriveShortcut {
  id: string;
  resource_type: BatchItemType;
  name: string;
  location: string;
  recorded_at: string;
}

export interface ActivityEntry {
  id: string;
  action: string;
  resource_type:
    BatchItemType | "selection" | "share" | "upload_request" | "team_space";
  resource_id?: string;
  resource_name?: string;
  owner_email?: string;
  via_share: boolean;
  recorded_at: string;
}

export type TeamRole = "owner" | "editor" | "viewer";

export interface TeamSpace {
  id: string;
  name: string;
  description: string;
  owner_user_id: string;
  root_folder_id: string | null;
  role: TeamRole;
  is_deleted: boolean;
  created_at: string;
  updated_at: string;
}

export interface TeamMember {
  user_id: string;
  email: string;
  display_name: string;
  role: TeamRole;
  is_owner: boolean;
  created_at: string;
  updated_at: string;
}

export interface TeamFolder {
  id: string;
  name: string;
  parent_folder_id: string | null;
  is_team_root: boolean;
  inherit_permissions: boolean;
  is_deleted: boolean;
  deleted_at: string | null;
  expires_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface TeamFolderPermissionMember {
  user_id: string;
  role: Exclude<TeamRole, "owner">;
}

export interface TeamFolderPermissions {
  inherit_permissions: boolean;
  members: TeamFolderPermissionMember[];
}

export interface LoginSession {
  id: string;
  device: string;
  created_at: string;
  last_refreshed_at: string;
  expires_at: string;
  is_current: boolean;
}

export interface Page<T> {
  items: T[];
  has_more: boolean;
}

export type TagColor = "gray" | "blue" | "green" | "yellow" | "orange" | "red" | "purple" | "pink";

export interface Tag {
  id: string;
  name: string;
  color: TagColor | string;
  created_at: string;
  updated_at: string;
}

export interface SmartFilter {
  id: string;
  name: string;
  q: string;
  type: "all" | "file" | "folder";
  category: string;
  size_min: number | null;
  size_max: number | null;
  updated_within_days: number | null;
  sort: "name" | "size" | "created_at" | "updated_at";
  order: "asc" | "desc";
  tag_id: string | null;
  created_at: string;
  updated_at: string;
}

export interface StorageCategoryInsight {
  category: string;
  count: number;
  bytes: number;
}

export interface FolderStorageInsight {
  id: string;
  name: string;
  path: string;
  bytes: number;
}

export interface DuplicateFileInsight {
  id: string;
  name: string;
  path: string;
  size: number;
  updated_at: string;
}

export interface DuplicateGroupInsight {
  sha256_hash: string;
  file_count: number;
  bytes_per_file: number;
  reclaimable_bytes: number;
  files: DuplicateFileInsight[];
}

export interface StorageInsights {
  usage: StorageUsage;
  categories: StorageCategoryInsight[];
  top_files: File[];
  top_folders: FolderStorageInsight[];
  duplicate_groups: DuplicateGroupInsight[];
}
