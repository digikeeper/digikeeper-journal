package compaction

import (
	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
)

// CompactRequest specifies which partition to compact.
// The compactor reads applied candidates from storage directly.
type CompactRequest struct {
	Partition core.Partition `json:"partition"`
}
