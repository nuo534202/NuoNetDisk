# Changelog

## Unreleased

### Features

- Share links 2.0: share management page, public file/folder browsing, file previews, direct downloads, optional password protection, optional download limits, and shared-folder ZIP downloads.
- Global search across the drive with type, category, size, and modified-date filters plus sorting.
- Upload queue with multi-file selection, concurrent uploads, per-file progress, cancel, and retry.
- Batch operations: multi-select files and folders, then move, soft-delete, or download them as a streaming ZIP archive.
- Favorites, recent files, and a personal activity log for files, folders, shares, archives, and versions.
- Per-user storage quotas with usage split into current files, version history, recycle-bin contents, and pending cleanup.
- File version history with streaming version upload, download, and restore while retaining the original file identity.
- Account security: password changes, active-device listing, single-device sign-out, and global sign-out.
- Recycle-bin cleanup now queues current and historical objects and retries RustFS deletion failures.
- Admin activity view reports account-level actions without exposing private resource names or IDs.
- File requests: public upload links with expiry, optional passwords, use limits, per-file size limits, revocation, and direct-to-folder uploads.
- Media library with image, video, and audio browsing plus byte-range support for seeking without full-file re-downloads.
- PWA support: web manifest, offline app shell, install prompt, safe-area handling, and mobile-first touch targets.
- WebDAV access for non-admin users with streaming uploads, quota reservations, version-preserving overwrites, recycle-bin deletes, move/rename, and single-file copy.
- Team spaces with owner, editor, and viewer roles; owner-managed membership; shared folder trees; team file versions; and space deletion through the owner's recycle bin.
- Explicit folder permission inheritance: team folders inherit the space role by default, while non-root folders can define member overrides that apply to their descendants.
- Team experience completion: permission-aware team search, team media library, team storage usage, team recycle bin with restore/purge, and owner-managed read-only team share links.
- Upload and organization experience: drag-and-drop uploads, browser folder uploads with nested folder creation, configurable filename conflict policies, tags for files and folders, saved smart search filters, and a storage insights page with category totals, largest items, and duplicate-file detection.

### Security

- MIME types are detected server-side from file content; client-declared Content-Type is no longer trusted.
- Upload request bodies are capped with `http.MaxBytesReader` before multipart parsing.
- Preview responses for active content (SVG/HTML/XML) are sandboxed with a restrictive CSP.
- Share tokens are redacted from request logs.
- JWT access tokens are bound to a revocable database-backed login session. Existing refresh tokens are revoked once during the login-session migration.
- Nginx access logs omit query strings so bearer-token download links are not recorded.
- Avatar uploads use a hard request limit, opaque object keys, and server-side MIME detection; profile updates no longer accept a client-supplied internal object key.
- Download and preview filenames use RFC 5987-safe `Content-Disposition` headers.
- Public request uploads require a known body length, enforce request and account limits before reading, use opaque object keys, and release claimed request uses on failure.
- WebDAV Basic authentication is restricted to non-admin users and verifies declared PUT body lengths before committing metadata.
- Every team read and write resolves membership plus the nearest non-inheriting folder permission before accessing metadata or object storage.
- Removing a team member also removes that member's folder permission overrides from the affected team space.
- Team search and media results are filtered by effective folder permissions, and owner-only team share and purge actions are enforced server-side.

### Infrastructure

- Replaced MinIO with RustFS 1.0.7 (S3-compatible object store) after MinIO discontinued community images; the backend keeps using the minio-go SDK, its configuration moved to `S3_*` variables with legacy `MINIO_*` names still accepted, and the admin dashboard now reports the store as `services.object_storage`.
- Added an opt-in PostgreSQL integration test for the search SQL (`E2E_DATABASE_URL`).
- Added an opt-in PostgreSQL integration test covering quota reservations, version restore, favorites, recycle-bin restore and purge, activity records, and refresh-token session rotation (`E2E_DATABASE_URL`).
- Added an opt-in PostgreSQL integration test covering file requests, media filtering, and WebDAV path operations (`E2E_DATABASE_URL`).
- Added an opt-in PostgreSQL integration test covering team membership, effective folder permissions, cross-account isolation, team quota ownership, version restore, and team-space deletion (`E2E_DATABASE_URL`).
- Added an opt-in PostgreSQL integration test covering upload conflict policies, tag CRUD and assignment, tag-based search, smart filters, and storage insights (`E2E_DATABASE_URL`).

## v0.1.0 (2026-06-17)

### Features

- User registration, login, JWT access/refresh token rotation, and logout
- File upload with size limit enforcement, streaming download, rename, move, and soft-delete
- Folder create, list, rename, move, and soft-delete with cascade
- Share link creation, revocation, and token-based access
- Recycle bin with soft-delete, restore, permanent delete, and scheduled cleanup
- Rate limiting (per-IP, per-user, per-auth-endpoint)
- CORS configuration, request logging, panic recovery middleware
- Graceful server shutdown with context propagation
- Automated database migrations on startup

### Frontend

- React + TypeScript + Vite with React Router
- Dashboard with file/folder listing, upload, download, rename, move, delete
- Login and registration pages
- Profile page for display name updates
- Recycle bin page for restore and permanent delete
- Shared files page for accessing shared resources
- Auth state management with automatic token refresh

### Infrastructure

- Docker Compose setup for PostgreSQL, MinIO, backend, and frontend
- Production Dockerfiles with multi-stage builds
- Nginx config with API reverse proxy
- Environment-based configuration

### Security

- Passwords hashed with bcrypt (cost 10)
- JWT access tokens with configurable expiry
- Refresh token rotation with revocation
- File size limits enforced before reading body
- Internal UUID-based object keys (no user-supplied filenames in MinIO)
- Server-side MIME type detection
- Path traversal prevention
- Per-operation authorization checks

### Notes

- Initial MVP release
- Zero test coverage in previous state — test infrastructure added in this release
- File preview not yet implemented
- Folder permission inheritance model not yet implemented
- CI/CD pipeline not yet configured
