package application

import (
	"context"
	"encoding/json"
	"time"

	"muralwitness/internal/archive"
	"muralwitness/internal/persistence"
)

func (s *Service) Seal(caseID string, cmd SealCommand) (CommandResult, error) {
	if err := validateMeta(cmd.Meta, false); err != nil {
		return CommandResult{}, err
	}
	if err := authorize(cmd.Meta, "archivist"); err != nil {
		return CommandResult{}, err
	}
	release, err := s.exec.acquire(context.Background(), caseID)
	if err != nil {
		return CommandResult{}, err
	}
	defer release()
	fp := fingerprint(cmd)
	if old, ok, err := s.store.Idempotency(caseID, cmd.Meta.RequestID, fp); err != nil {
		return CommandResult{}, err
	} else if ok {
		return CommandResult{StatusCode: old.StatusCode, Body: old.Body, Replayed: true}, nil
	}
	snap, err := s.store.Load(caseID)
	if err != nil {
		return CommandResult{}, err
	}
	if snap.Case.Revision != cmd.Meta.ExpectedRevision {
		return CommandResult{}, &RevisionConflict{Expected: cmd.Meta.ExpectedRevision, Actual: snap.Case.Revision}
	}
	integrity, err := s.store.VerifyIntegrity(caseID)
	if err != nil {
		return CommandResult{}, err
	}
	if !integrity.Valid || integrity.SnapshotRevision != snap.Case.Revision || integrity.AuditFrameCount != int(snap.Case.Revision) {
		return CommandResult{}, &RequestError{Field: "case", Message: "封存前案件修订或事件摘要链校验未通过"}
	}
	root, err := s.store.EventRoot(caseID)
	if err != nil {
		return CommandResult{}, err
	}
	auditFrames, err := s.store.Audit(caseID)
	if err != nil {
		return CommandResult{}, err
	}
	frames := make([]archive.EventFrame, 0, len(auditFrames))
	for _, frame := range auditFrames {
		frames = append(frames, archive.EventFrame{Revision: frame.Revision, PreviousDigest: frame.PreviousDigest, Digest: frame.Digest, Payload: append([]byte(nil), frame.Payload...)})
	}
	body, digest, err := s.archive.Build(snap.Case, root, frames)
	if err != nil {
		return CommandResult{}, err
	}
	c := snap.Case.Clone()
	now := s.clock.Now()
	event, err := c.Seal(digest, cmd.Meta.ActorID, now)
	if err != nil {
		return CommandResult{}, err
	}
	res, err := response(c, false)
	if err != nil {
		return CommandResult{}, err
	}
	rec := persistence.IdempotencyRecord{RequestID: cmd.Meta.RequestID, Fingerprint: fp, StatusCode: 200, Body: res.Body, Revision: c.Revision, CreatedAt: now}
	if err = s.store.Commit(c, event, rec, body, digest); err != nil {
		return CommandResult{}, err
	}
	return res, nil
}
func (s *Service) DownloadArchive(caseID string) ([]byte, string, error) {
	body, digest, err := s.store.Archive(caseID)
	if err != nil {
		return nil, "", err
	}
	return body, digest, nil
}
func (s *Service) VerifyArchive(caseID string) (archive.Verification, error) {
	snap, err := s.store.Load(caseID)
	if err != nil {
		return archive.Verification{}, err
	}
	body, _, err := s.store.Archive(caseID)
	if err != nil {
		return archive.Verification{}, err
	}
	root, err := s.store.EventRoot(caseID)
	if err != nil {
		return archive.Verification{}, err
	}
	acceptedRoot, err := s.store.EventRootAt(caseID, snap.Case.Revision-1)
	if err != nil {
		return archive.Verification{}, err
	}
	return s.archive.Verify(body, snap.Case, root, acceptedRoot)
}
func marshalResult(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

var _ = time.Time{}
