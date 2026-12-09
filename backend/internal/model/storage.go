package model

type StorageUsage struct {
	UsedBytes    int64  `json:"used_bytes"`
	ActiveBytes  int64  `json:"active_bytes"`
	HistoryBytes int64  `json:"history_bytes"`
	TrashBytes   int64  `json:"trash_bytes"`
	PendingBytes int64  `json:"pending_bytes"`
	QuotaBytes   *int64 `json:"quota_bytes"`
}
