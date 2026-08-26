package persistence

import (
	"encoding/json"
	"time"

	"muralwitness/internal/domain"
)

type IdempotencyRecord struct {
	RequestID   string          `json:"request_id"`
	Fingerprint string          `json:"fingerprint"`
	StatusCode  int             `json:"status_code"`
	Body        json.RawMessage `json:"body"`
	Revision    int64           `json:"revision"`
	CreatedAt   time.Time       `json:"created_at"`
}
type Snapshot struct {
	Case          *domain.Case                 `json:"case"`
	Idempotency   map[string]IdempotencyRecord `json:"idempotency"`
	Archive       json.RawMessage              `json:"archive,omitempty"`
	ArchiveDigest string                       `json:"archive_digest,omitempty"`
	UpdatedAt     time.Time                    `json:"updated_at"`
}
type AuditFrame struct {
	Length         int             `json:"length"`
	Revision       int64           `json:"revision"`
	PreviousDigest string          `json:"previous_digest"`
	Digest         string          `json:"digest"`
	Payload        json.RawMessage `json:"payload"`
}

type IdempotencyConflict struct{}

func (*IdempotencyConflict) Error() string { return "request_id 已用于不同请求" }

type NotFound struct{ CaseID string }

func (e *NotFound) Error() string { return "案件不存在: " + e.CaseID }

type CorruptAudit struct{ Reason string }

func (e *CorruptAudit) Error() string { return "审计链损坏: " + e.Reason }
