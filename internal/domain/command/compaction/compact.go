package compaction

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/digikeeper/digikeeper-journal/internal/domain/command/model"
	"github.com/digikeeper/digikeeper-journal/internal/infrastructure/storefs"
)

// errNothingToCompact unwinds the transaction when there is no work, so the
// empty case releases the lock through the same path as every other exit.
var errNothingToCompact = errors.New("compact: nothing to compact")

// Compact installs a validated rewrite under the exclusive lock. Cleanup,
// indexing and audit are best-effort after the partition has been replaced.
func (s *Service) Compact(ctx context.Context, req CompactRequest) error {
	var appliedCount, totalRecords int

	err := s.lock.WithExclusive(ctx, func(tx storefs.WriteTx) error {
		applied, err := s.candidates.ListApplied(ctx, tx, req.Partition)
		if err != nil {
			return fmt.Errorf("compact: list applied: %w", err)
		}
		if len(applied) == 0 {
			s.logger.InfoContext(ctx, "no applied candidates, nothing to compact",
				slog.String("partition", req.Partition.String()))
			return errNothingToCompact
		}

		records, err := s.journalStorage.ReadPartition(ctx, tx, req.Partition)
		if err != nil {
			return fmt.Errorf("compact: read partition %s: %w", req.Partition, err)
		}

		plan, err := model.Compact(records, applied)
		if err != nil {
			return fmt.Errorf("compact: plan partition %s: %w", req.Partition, err)
		}
		for _, skip := range plan.Skipped {
			s.logger.WarnContext(ctx, "skipping candidate with mismatched record revision",
				slog.String("candidate_id", skip.CandidateID),
				slog.String("record_id", skip.RecordID),
				slog.Int("candidate_revision", skip.Expected),
				slog.Int("current_revision", skip.Current))
		}
		appliedCount, totalRecords = plan.Applied, len(plan.Records)

		// Atomic rewrite.
		if err := s.journalStorage.ReplacePartition(ctx, tx, req.Partition, plan.Records); err != nil {
			return fmt.Errorf("compact: rewrite partition %s: %w", req.Partition, err)
		}

		// Delete compacted candidates (best-effort).
		ids := make([]string, len(applied))
		for i, c := range applied {
			ids[i] = c.ID
		}
		if err := s.candidates.DeleteApplied(ctx, tx, req.Partition, ids); err != nil {
			s.logger.ErrorContext(ctx, "delete applied failed, will re-apply on next run",
				slog.String("partition", req.Partition.String()),
				slog.Any("error", err))
		}

		// Rebuild index (best-effort).
		if err := s.index.RebuildPartition(ctx, req.Partition, plan.Records); err != nil {
			s.logger.ErrorContext(ctx, "index rebuild failed, partition is consistent but index may be stale",
				slog.String("partition", req.Partition.String()),
				slog.Any("error", err))
		}

		// Candidate audit (best-effort).
		event := CandidateAuditEvent{
			Partition:    req.Partition,
			AppliedCount: appliedCount,
			CompletedAt:  time.Now().UTC(),
		}
		if err := s.candidates.AuditAppend(ctx, tx, event); err != nil {
			s.logger.ErrorContext(ctx, "candidate audit append failed",
				slog.String("partition", req.Partition.String()),
				slog.Any("error", err))
		}
		return nil
	})
	switch {
	case errors.Is(err, errNothingToCompact):
		return nil
	case err != nil:
		return err
	}

	s.logger.InfoContext(ctx, "compaction completed",
		slog.String("partition", req.Partition.String()),
		slog.Int("applied", appliedCount),
		slog.Int("total_records", totalRecords),
	)

	return nil
}
