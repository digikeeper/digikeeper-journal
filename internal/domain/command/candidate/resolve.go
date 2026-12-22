package candidate

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/digikeeper/digikeeper-journal/internal/domain/command/model"
	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
	"github.com/digikeeper/digikeeper-journal/internal/infrastructure/storefs"
)

// Resolve commits one complete decision for the locked pending partition.
func (s *Service) Resolve(
	ctx context.Context,
	partition core.Partition,
	req ResolveRequest,
) ([]model.Candidate, error) {
	var batch model.ResolvedBatch
	err := s.storage.WithExclusive(ctx, func(tx storefs.WriteTx) error {
		pending, err := s.storage.ListPending(ctx, tx, partition)
		if err != nil {
			return fmt.Errorf("candidate: list pending: %w", err)
		}
		batch, err = req.Resolve(pending, time.Now().UTC())
		if err != nil {
			return fmt.Errorf("candidate: resolve partition %s: %w", partition, err)
		}
		if err := s.storage.MoveCandidates(ctx, tx, partition, batch.Applied, batch.Denied); err != nil {
			return fmt.Errorf("candidate: move candidates: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.logger.InfoContext(ctx, "candidates resolved",
		slog.String("partition", partition.String()),
		slog.String("resolved_by", req.ResolvedBy),
		slog.Int("applied", len(batch.Applied)),
		slog.Int("denied", len(batch.Denied)),
	)

	return batch.All, nil
}
