package service

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

const cleanupBatchSize = 100

type CleanupService struct {
	bin      *RecycleBinService
	interval time.Duration
}

func NewCleanupService(bin *RecycleBinService, interval time.Duration) *CleanupService {
	return &CleanupService{bin: bin, interval: interval}
}

func (s *CleanupService) Start(ctx context.Context) {
	expiry := time.NewTicker(s.interval)
	defer expiry.Stop()
	retry := time.NewTicker(time.Minute)
	defer retry.Stop()

	s.expire(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-expiry.C:
			s.expire(ctx)
		case <-retry.C:
			s.cleanObjects(ctx)
		}
	}
}

func (s *CleanupService) expire(ctx context.Context) {
	cutoff := time.Now().Add(-s.bin.retention)
	items, err := s.bin.trash.Expired(ctx, cutoff, cleanupBatchSize)
	if err != nil {
		log.Print("failed to list expired recycle bin items")
		return
	}
	for _, item := range items {
		_, err := s.bin.trash.Purge(ctx, item, &cutoff)
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			log.Print("failed to queue an expired recycle bin item")
		}
	}
	s.cleanObjects(ctx)
}

func (s *CleanupService) cleanObjects(ctx context.Context) {
	keys, err := s.bin.objects.DueObjects(ctx, cleanupBatchSize)
	if err != nil {
		log.Print("failed to list objects pending deletion")
		return
	}
	for _, key := range keys {
		if ctx.Err() != nil {
			return
		}
		objectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := s.bin.objects.DeleteDueObject(objectCtx, key, s.bin.storage.Delete)
		cancel()
		if err != nil {
			log.Print("object deletion will be retried")
		}
	}
}
