package persistence

import "muralwitness/internal/domain"

type IntegrityReport struct {
	CaseID           string                    `json:"case_id"`
	Valid            bool                      `json:"valid"`
	SnapshotRevision int64                     `json:"snapshot_revision"`
	AuditFrameCount  int                       `json:"audit_frame_count"`
	EventRootDigest  string                    `json:"event_root_digest"`
	ArchiveDigest    string                    `json:"archive_digest,omitempty"`
	DomainFindings   []domain.IntegrityFinding `json:"domain_findings"`
	Checks           []string                  `json:"checks"`
}

func (s *Store) VerifyIntegrity(id string) (IntegrityReport, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot, err := s.loadUnlocked(id)
	if err != nil {
		return IntegrityReport{}, err
	}
	frames, err := s.scanAuditUnlocked(id, false)
	if err != nil {
		return IntegrityReport{}, err
	}
	report := IntegrityReport{
		CaseID:           id,
		SnapshotRevision: snapshot.Case.Revision,
		AuditFrameCount:  len(frames),
		ArchiveDigest:    snapshot.ArchiveDigest,
		DomainFindings:   snapshot.Case.ValidateIntegrity(),
		Checks:           []string{"snapshot_json", "event_frame_lengths", "event_digest_chain"},
	}
	if len(frames) > 0 {
		report.EventRootDigest = frames[len(frames)-1].Digest
	}
	if int64(len(frames)) != snapshot.Case.Revision {
		report.DomainFindings = append(report.DomainFindings, domain.IntegrityFinding{Code: "audit_revision_mismatch", Message: "审计帧数量与快照修订不一致"})
	} else {
		report.Checks = append(report.Checks, "revision_continuity")
	}
	report.Valid = len(report.DomainFindings) == 0
	return report, nil
}
