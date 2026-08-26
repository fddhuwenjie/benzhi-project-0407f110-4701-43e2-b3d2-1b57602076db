package archive

import (
	"encoding/json"
	"time"

	"muralwitness/internal/domain"
)

const FormatVersion = "mural-treatment-archive-v1"

type EvidenceItem struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Digest string `json:"digest"`
}
type EventFrame struct {
	Revision       int64           `json:"revision"`
	PreviousDigest string          `json:"previous_digest"`
	Digest         string          `json:"digest"`
	Payload        json.RawMessage `json:"payload"`
}
type Certificate struct {
	FormatVersion      string    `json:"format_version"`
	CertificateID      string    `json:"certificate_id"`
	CaseID             string    `json:"case_id"`
	CaveName           string    `json:"cave_name"`
	MuralName          string    `json:"mural_name"`
	AcceptedRevision   int64     `json:"accepted_revision"`
	BaselineFrozenAt   time.Time `json:"baseline_frozen_at"`
	PlanFrozenAt       time.Time `json:"plan_frozen_at"`
	AcceptedAt         time.Time `json:"accepted_at"`
	ZoneCount          int       `json:"zone_count"`
	BatchCount         int       `json:"batch_count"`
	DeviationCount     int       `json:"deviation_count"`
	ObservationCount   int       `json:"observation_count"`
	ReviewerID         string    `json:"reviewer_id"`
	Conclusion         string    `json:"conclusion"`
	EventRootDigest    string    `json:"event_root_digest"`
	EvidenceRootDigest string    `json:"evidence_root_digest"`
}
type Package struct {
	Certificate  Certificate                `json:"certificate"`
	Baseline     json.RawMessage            `json:"baseline"`
	Plan         json.RawMessage            `json:"plan"`
	Batches      []domain.TreatmentBatch    `json:"batches"`
	Deviations   []domain.Deviation         `json:"deviations"`
	Observations []domain.ObservationWindow `json:"observations"`
	Acceptance   domain.AcceptanceDecision  `json:"acceptance"`
	Evidence     []EvidenceItem             `json:"evidence"`
	EventFrames  []EventFrame               `json:"event_frames"`
}
type VerificationCheck struct {
	Name     string `json:"name"`
	Valid    bool   `json:"valid"`
	Message  string `json:"message"`
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
}
type Verification struct {
	Valid              bool                `json:"valid"`
	FinalStatus        domain.Status       `json:"final_status"`
	ArchiveDigest      string              `json:"archive_digest"`
	EventRootDigest    string              `json:"event_root_digest"`
	EvidenceRootDigest string              `json:"evidence_root_digest"`
	CaseID             string              `json:"case_id"`
	Revision           int64               `json:"revision"`
	Checks             []VerificationCheck `json:"checks"`
	MismatchReasons    []string            `json:"mismatch_reasons"`
}
