package model

type StorageUsage struct {
	UsedBytes    int64  `json:"used_bytes"`
	ActiveBytes  int64  `json:"active_bytes"`
	HistoryBytes int64  `json:"history_bytes"`
	TrashBytes   int64  `json:"trash_bytes"`
	PendingBytes int64  `json:"pending_bytes"`
	QuotaBytes   *int64 `json:"quota_bytes"`
}

type StorageCategoryInsight struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
	Bytes    int64  `json:"bytes"`
}

type FolderStorageInsight struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

type DuplicateFileInsight struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	UpdatedAt string `json:"updated_at"`
}

type DuplicateGroupInsight struct {
	SHA256Hash       string                 `json:"sha256_hash"`
	FileCount        int                    `json:"file_count"`
	BytesPerFile     int64                  `json:"bytes_per_file"`
	ReclaimableBytes int64                  `json:"reclaimable_bytes"`
	Files            []DuplicateFileInsight `json:"files"`
}

type StorageInsights struct {
	Usage           StorageUsage             `json:"usage"`
	Categories      []StorageCategoryInsight `json:"categories"`
	TopFiles        []File                   `json:"top_files"`
	TopFolders      []FolderStorageInsight   `json:"top_folders"`
	DuplicateGroups []DuplicateGroupInsight  `json:"duplicate_groups"`
}
