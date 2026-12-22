package compaction

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/digikeeper/digikeeper-journal/internal/domain/command/model"
	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
	"github.com/digikeeper/digikeeper-journal/internal/infrastructure/storefs"
)

// Compact installs a validated rewrite under the exclusive lock. Cleanup,
// indexing and audit are best-effort after the partition has been replaced.
func (s *Service) Compact(ctx context.Context, partition core.Partition) error {
	return s.lock.WithExclusive(ctx, func(tx storefs.WriteTx) error {
		applied, err := s.candidates.ListApplied(ctx, tx, partition)
		if err != nil {
			return fmt.Errorf("compact: list applied: %w", err)
		}
		if len(applied) == 0 {
			s.logger.InfoContext(ctx, "no applied candidates, nothing to compact",
				slog.String("partition", partition.String()))
			return nil
		}

		records, err := s.journalStorage.ReadPartition(ctx, tx, partition)
		if err != nil {
			return fmt.Errorf("compact: read partition %s: %w", partition, err)
		}

		plan, err := model.Compact(records, applied)
		if err != nil {
			return fmt.Errorf("compact: plan partition %s: %w", partition, err)
		}
		for _, skip := range plan.Skipped {
			s.logger.WarnContext(ctx, "skipping candidate with mismatched record revision",
				slog.String("candidate_id", skip.CandidateID),
				slog.String("record_id", skip.RecordID),
				slog.Int("candidate_revision", skip.Expected),
				slog.Int("current_revision", skip.Current))
		}

		// Atomic rewrite.
		if err := s.journalStorage.ReplacePartition(ctx, tx, partition, plan.Records); err != nil {
			return fmt.Errorf("compact: rewrite partition %s: %w", partition, err)
		}

		// Delete compacted candidates (best-effort).
		if err := s.candidates.DeleteApplied(ctx, tx, partition, plan.ConsumedIDs); err != nil {
			s.logger.ErrorContext(ctx, "delete applied failed, will re-apply on next run",
				slog.String("partition", partition.String()),
				slog.Any("error", err))
		}

		// Rebuild index (best-effort).
		if err := s.index.RebuildPartition(ctx, partition, plan.Records); err != nil {
			s.logger.ErrorContext(ctx, "index rebuild failed, partition is consistent but index may be stale",
				slog.String("partition", partition.String()),
				slog.Any("error", err))
		}

		// Candidate audit (best-effort).
		event := plan.Audit(partition, time.Now().UTC())
		if err := s.candidates.AuditAppend(ctx, tx, event); err != nil {
			s.logger.ErrorContext(ctx, "candidate audit append failed",
				slog.String("partition", partition.String()),
				slog.Any("error", err))
		}
		s.logger.InfoContext(ctx, "compaction completed",
			slog.String("partition", partition.String()),
			slog.Int("applied", plan.Applied),
			slog.Int("total_records", len(plan.Records)))
		return nil
	})
}
