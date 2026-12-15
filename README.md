# NuoNetDisk

NuoNetDisk is a self-hosted cloud storage platform. Upload, organize, and share your files through your browser — no third-party cloud provider required.

## Features

- **File management** — Upload, download, rename, and organize files in a folder hierarchy.
- **Folder navigation** — Create folders, drill into subdirectories, and navigate with breadcrumb trails.
- **Upload queue** — Select multiple files at once and watch each upload's progress; cancel and retry individual uploads.
- **Flexible uploads** — Drag and drop files onto the dashboard, upload an entire browser folder with its directory structure, and choose how filename conflicts are handled: keep both, replace, skip, or stop with an error.
- **Global search** — Search names across the entire drive and filter by type, category, size, and modified date.
- **Tags and smart filters** — Apply reusable tags to files and folders, filter search by tag, and save the current search criteria as a smart filter for later use.
- **Storage insights** — Review usage by file type, find the largest files and folders, and identify duplicate files with reclaimable space.
- **Batch operations** — Select multiple files and folders to move, delete, or download as a single ZIP archive.
- **Share links 2.0** — Create share links for files or folders with expiry, an optional password, and an optional download limit. The share page supports folder browsing, previews, file downloads, and downloading the whole folder as ZIP. Manage and revoke links from the Shares page.
- **Favorites and recent files** — Star files or folders for quick access and reopen files you recently uploaded, downloaded, or previewed.
- **Storage quotas** — See current files, version history, recycle-bin contents, and pending cleanup in one usage meter. Administrators can set or clear a per-user quota.
- **File version history** — Upload a new version while keeping the file's ID, name, and location. Download or restore an earlier version from a dedicated history page.
- **Activity log** — Track uploads, downloads, previews, moves, renames, recycle-bin actions, shares, archives, and version changes. Administrators see account-level activity without private file names.
- **Account security** — Change your password, view active devices, sign out one device, or sign out everywhere.
- **File requests** — Create public upload links with expiry, an optional password, use limits, and per-file size limits. Visitors upload directly into a chosen folder without an account.
- **Media library** — Browse all images, videos, and audio in one place. Range requests let media players seek without re-downloading whole files.
- **PWA and mobile experience** — Install NuoNetDisk on a phone, use larger touch targets, and load the cached app shell offline.
- **WebDAV** — Mount your drive from a desktop client using non-admin email and password credentials. Files stream through the same authorization, quota, version, and recycle-bin rules.
- **Team spaces** — Create shared spaces with owner, editor, and viewer members. Team files use the owner's storage quota and keep the same streaming, version-history, preview, and recycle-bin guarantees.
- **Folder permission inheritance** — Team folders inherit the space role by default. An owner can turn off inheritance on any non-root folder and grant explicit viewer or editor access; descendants use the nearest non-inheriting ancestor.
- **Team search and media** — Search team files and folders and browse team media with effective folder permissions applied before results are returned.
- **Team recycle bin and shares** — Editors can restore deleted team items, owners can permanently remove them, and owners can create, review, and revoke read-only team share links.
- **Team storage visibility** — Team members can see active, version-history, recycle-bin, and pending-upload usage for their space.
- **Recycle bin** — Deleted files and folders are soft-deleted with automatic expiration. Restore them before permanent deletion. Object-storage cleanup is queued and retried if RustFS is temporarily unavailable.
- **Account management** — Register with email and password and update your display name, bio, gender, and avatar.
- **JWT authentication** — Login state persists with rotating access and refresh tokens. Access tokens are bound to a revocable login session.
- **End-to-end self-hosted** — Your data stays on your infrastructure. No data leaves your PostgreSQL and RustFS instances.

## Quick Start

Requires Docker and Docker Compose.

```bash
# 1. Clone the repository
git clone git@github.com:nuo534202/NuoNetDisk.git
cd nuonetdisk

# 2. Copy environment config
cp .env.example .env

# 3. Start the application
docker compose up -d
```

Open **http://localhost:3000** in your browser. The first startup may take a minute while the frontend compiles.

> **Storage note:** This stack previously used MinIO, which no longer publishes community images. It now runs RustFS, an S3-compatible object store with the same API and ports (web console at http://localhost:9001). To copy files out of an old MinIO deployment into RustFS, mirror the bucket once with the MinIO client (`mc`) while the old server is temporarily running:
>
> ```bash
> docker run -d --name minio-old -p 19005:9000 \
>   -e MINIO_ROOT_USER=nuonetdisk -e MINIO_ROOT_PASSWORD=nuonetdisk_dev \
>   -v nuonetdisk_minio_data:/bitnami/minio/data bitnamilegacy/minio:latest
> mc alias set old http://localhost:19005 nuonetdisk nuonetdisk_dev
> mc alias set new http://localhost:9000 nuonetdisk nuonetdisk_dev
> mc mirror --overwrite old/nuonetdisk new/nuonetdisk
> docker rm -f minio-old
> ```

### What runs inside Docker

| Service                | Access                | Purpose                    |
| ---------------------- | --------------------- | -------------------------- |
| Frontend & Admin Panel | http://localhost:3000 | Web interface, Admin Panel |
| Backend API            | http://localhost:8080 | REST API                   |
| RustFS Console         | http://localhost:9001 | Object storage admin       |

## Admin Panel

Access the admin panel at **http://localhost:3000** after signing in with an admin account.

### Default Admin Account

An admin account is automatically created on first startup and cannot be modified. Use these credentials to sign in:

| Setting        | Default (dev)       | Note                               |
| -------------- | ------------------- | ---------------------------------- |
| Admin email    | `admin@example.com` | Set via `ADMIN_EMAIL` in `.env`    |
| Admin password | `admin123`          | Set via `ADMIN_PASSWORD` in `.env` |

After signing in at http://localhost:3000/login, click **Admin Panel** in the top navigation bar to access the dashboard.

The admin panel provides:

- **Project info** — Application name, version, uptime, Go runtime version.
- **Service health** — Live status indicators for PostgreSQL, RustFS, and the backend server.
- **System resources** — Goroutine count, memory allocation, GC cycles.
- **Storage statistics** — Total users, files, folders, storage usage, active shares, recycle bin count.
- **User management** — View registered users and set per-user storage quotas.

## Getting started

1. Open http://localhost:3000 and click **Create one** to register a new account.
2. Enter your email and password (at least 8 characters).
3. Sign in and upload your first file via the **Upload file** button.
4. Create folders to stay organized — use the **+ New folder** button.
5. Download files with the download button next to each file entry.
6. Deleted files go to **Recycle bin** (accessible from the top bar) where you can restore or permanently delete them.
7. Share files or folders with the share button on any row. Choose an expiry, an optional password, and an optional download limit, then copy the generated link.
8. Open the **Shares** page to see every link you created, copy it, open it, or revoke it.
9. Star important files or folders and open **Favorites** for quick access. **Recent** shows the files you last uploaded, downloaded, previewed, or restored from version history.
10. Choose **Version history** on a file to upload a new version, download an old version, or restore one.
11. Open **Profile** to view storage usage, then **Account security** to change your password or manage devices.
12. Open **Media** to browse every image, video, and audio file in your drive.
13. Open **Requests** to create a public upload link, set its password, expiry, use limit, and maximum file size, then share it with a visitor.
14. A visitor opens the `/r/<request-token>` link, enters the request password if required, and uploads a file into your chosen destination.
15. Install the site as a PWA from your mobile browser's install prompt for a standalone app shell.
16. Open **Teams** to create a team space, invite members as viewers or editors, and upload files into a shared folder tree.
17. As a team owner, choose **Permissions** on a non-root team folder to inherit the space role or set explicit member overrides.
18. Use **Search this team space**, **Media**, **Recycle bin**, and **Shares** inside a team space to manage team content without leaving the team workflow.
19. Drag files onto the main file area or choose **Upload Folder** to recreate and upload a browser folder tree.
20. Use the **Conflicts** selector before uploading to keep both copies, replace the existing file, skip duplicates, or stop with an error.
21. Use the **Tags** action on any file or folder to create, assign, or remove tags. Filter search results by tag from the search panel.
22. In the search panel, choose filters and select **Save filter** to reuse them later from **Saved filters**.
23. Open **Insights** from the dashboard toolbar to review storage usage, file-type breakdown, largest items, and duplicate files.

## WebDAV

Non-admin accounts can mount their entire drive at:

```text
http://localhost:3000/webdav/
```

Use your NuoNetDisk email and password as the WebDAV username and password. Supported operations include directory listing (`PROPFIND`), upload (`PUT`), folder creation (`MKCOL`), move/rename (`MOVE`), delete (`DELETE`), file download (`GET`), and single-file `COPY`. Folder `COPY` is intentionally not enabled; copy individual files instead.

WebDAV sends Basic credentials on every request, so expose it only through HTTPS in production. Failed uploads release their quota reservation, overwrites create a new file version, and deletes enter the recycle bin rather than permanently removing objects.

## Default configuration

Default credentials and ports are set in `.env.example`. Change these before any production use:

| Setting             | Default (dev)             | Note                                  |
| ------------------- | ------------------------- | ------------------------------------- |
| JWT secret          | `change-me-in-production` | **Must change before production**     |
| PostgreSQL password | `nuonetdisk_dev`          | Change for production                 |
| RustFS secret key   | `nuonetdisk_dev`          | Change for production                 |
| Max upload size     | 100 MB                    | Configurable via `MAX_UPLOAD_SIZE`    |
| Recycle bin expiry  | 30 days                   | Configurable via `RECYCLE_BIN_EXPIRY` |

## Security

- Passwords are hashed with bcrypt.
- File contents are stored in RustFS (S3-compatible object storage), never in the database.
- All file operations require authentication and authorization.
- File metadata (names, sizes) is stored in PostgreSQL; actual file objects are opaque keys in RustFS.
- Uploads are streamed directly to storage, with a hard request-body limit enforced before multipart parsing.
- MIME types are detected server-side from file content instead of trusting client headers.
- Share links are revocable, expirable, password-protectable, and optionally download-limited.
- Share passwords are hashed with bcrypt; password-protected share access uses short-lived signed tokens.
- Preview responses for SVG/XML/HTML are sandboxed with a restrictive Content-Security-Policy.
- Batch and shared-folder archives are streamed as ZIP without buffering file contents in memory.
- Download URLs are served through the backend — object storage keys are never exposed to the frontend.
- Access tokens are bound to a database-backed login session. Revoking a device invalidates its access and refresh tokens.
- Quota accounting includes current files, retained versions, recycle-bin contents, and objects queued for upload or deletion.
- Permanent deletion removes metadata first, queues the stored objects, and retries cleanup until RustFS confirms removal.
- File-request links are revocable, expirable, password-protectable, use-limited, and enforce a hard body size before reading the upload.
- Public request passwords are sent in a header, not a URL, and request tokens are random 256-bit capability values.
- WebDAV requires Basic authentication for a non-admin account and is scoped to that user's drive.
- Team resources enforce membership and effective folder permission on every read and write path; outsiders receive the same not-found response as nonexistent resources.
- Team folders use explicit inheritance: the effective role comes from the nearest non-inheriting ancestor, or the space membership when every ancestor inherits.
- Team search and media queries are filtered against the caller's effective folder permissions before metadata is returned.
- Team share management and permanent deletion are restricted to the space owner; editors can restore deleted team items but cannot purge them.
- Upload conflict checks, tags, smart filters, and storage insights are scoped to the authenticated user.
- Nginx access logs omit query strings, so bearer tokens passed by download links are not recorded.

## Architecture overview

NuoNetDisk uses three storage layers that work together:

- **PostgreSQL** — Stores metadata: users, files, folders, shares, requests, tags, smart filters, team spaces, members, folder permission overrides, and recycle-bin state.
- **RustFS** — Stores the actual file objects (S3-compatible, MinIO-API-compatible).
- **Backend (Go/Gin)** — REST API that mediates between the frontend, database, and object storage.

The frontend is a single-page application built with React and TypeScript (Vite).

## Development

See [AGENTS.md](./AGENTS.md) for project conventions and [api/openapi.yaml](./api/openapi.yaml) for the full API contract.

## License

See [LICENSE](./LICENSE) for details.
