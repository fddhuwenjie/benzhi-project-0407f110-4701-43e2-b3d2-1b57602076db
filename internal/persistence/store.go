package persistence

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"muralwitness/internal/domain"
)

type Store struct {
	root             string
	mu               sync.RWMutex
	idempotencyCache map[idempotencyCacheKey]IdempotencyRecord
}

type idempotencyCacheKey struct {
	caseID    string
	requestID string
}

func Open(root string) (*Store, error) {
	if root == "" {
		return nil, errors.New("数据目录不能为空")
	}
	if err := os.MkdirAll(filepath.Join(root, "cases"), 0700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(root, "audit"), 0700); err != nil {
		return nil, err
	}
	s := &Store{root: root, idempotencyCache: map[idempotencyCacheKey]IdempotencyRecord{}}
	if err := s.Recover(); err != nil {
		return nil, err
	}
	return s, nil
}
func (s *Store) snapshotPath(id string) string { return filepath.Join(s.root, "cases", id+".json") }
func (s *Store) auditPath(id string) string    { return filepath.Join(s.root, "audit", id+".frames") }
func (s *Store) Load(id string) (*Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loadUnlocked(id)
}
func (s *Store) loadUnlocked(id string) (*Snapshot, error) {
	b, err := os.ReadFile(s.snapshotPath(id))
	if os.IsNotExist(err) {
		return nil, &NotFound{CaseID: id}
	}
	if err != nil {
		return nil, err
	}
	var snap Snapshot
	if err = jsonUnmarshalStrict(b, &snap); err != nil {
		return nil, err
	}
	if snap.Idempotency == nil {
		snap.Idempotency = map[string]IdempotencyRecord{}
	}
	if findings := snap.Case.ValidateIntegrity(); len(findings) > 0 {
		return nil, &CorruptAudit{Reason: findings[0].Message}
	}
	return &snap, nil
}
func (s *Store) Create(c *domain.Case, rec IdempotencyRecord) (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(s.snapshotPath(c.CaseID)); err == nil {
		return nil, errors.New("案件标识已存在")
	}
	rec.Body = cloneBytes(rec.Body)
	snap := &Snapshot{Case: c.Clone(), Idempotency: map[string]IdempotencyRecord{rec.RequestID: rec}, UpdatedAt: rec.CreatedAt}
	auditSize := fileSize(s.auditPath(c.CaseID))
	if err := s.appendEventUnlocked(c.CaseID, c.Events[len(c.Events)-1]); err != nil {
		return nil, err
	}
	if err := s.writeSnapshotUnlocked(snap); err != nil {
		_ = os.Truncate(s.auditPath(c.CaseID), auditSize)
		return nil, err
	}
	stored := snap.Idempotency[rec.RequestID]
	stored.Body = cloneBytes(stored.Body)
	s.idempotencyCache[idempotencyCacheKey{caseID: c.CaseID, requestID: rec.RequestID}] = stored
	return cloneSnapshot(snap), nil
}
func (s *Store) Commit(c *domain.Case, event domain.Event, rec IdempotencyRecord, archive []byte, archiveDigest string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.loadUnlocked(c.CaseID)
	if err != nil {
		return err
	}
	if old, ok := snap.Idempotency[rec.RequestID]; ok {
		if old.Fingerprint != rec.Fingerprint {
			return &IdempotencyConflict{}
		}
		return nil
	}
	if snap.Case.Revision+1 != c.Revision {
		return errors.New("提交修订不连续")
	}
	if event.Revision != c.Revision {
		return errors.New("事件修订与案件不一致")
	}
	auditSize := fileSize(s.auditPath(c.CaseID))
	if err := s.appendEventUnlocked(c.CaseID, event); err != nil {
		return err
	}
	snap.Case = c.Clone()
	rec.Body = cloneBytes(rec.Body)
	snap.Idempotency[rec.RequestID] = rec
	snap.UpdatedAt = rec.CreatedAt
	if archive != nil {
		snap.Archive = append([]byte(nil), archive...)
		snap.ArchiveDigest = archiveDigest
	}
	if err := s.writeSnapshotUnlocked(snap); err != nil {
		_ = os.Truncate(s.auditPath(c.CaseID), auditSize)
		return err
	}
	cached := snap.Idempotency[rec.RequestID]
	cached.Body = cloneBytes(cached.Body)
	s.idempotencyCache[idempotencyCacheKey{caseID: c.CaseID, requestID: rec.RequestID}] = cached
	return nil
}

func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}
func (s *Store) Idempotency(id, requestID, fingerprint string) (IdempotencyRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := idempotencyCacheKey{caseID: id, requestID: requestID}
	if r, ok := s.idempotencyCache[key]; ok {
		if r.Fingerprint != fingerprint {
			return IdempotencyRecord{}, false, &IdempotencyConflict{}
		}
		r.Body = cloneBytes(r.Body)
		return r, true, nil
	}
	snap, err := s.loadUnlocked(id)
	if err != nil {
		return IdempotencyRecord{}, false, err
	}
	r, ok := snap.Idempotency[requestID]
	if !ok {
		return IdempotencyRecord{}, false, nil
	}
	if r.Fingerprint != fingerprint {
		return IdempotencyRecord{}, false, &IdempotencyConflict{}
	}
	cached := r
	cached.Body = cloneBytes(r.Body)
	s.idempotencyCache[key] = cached
	r.Body = cloneBytes(r.Body)
	return r, true, nil
}
func (s *Store) Archive(id string) ([]byte, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snap, err := s.loadUnlocked(id)
	if err != nil {
		return nil, "", err
	}
	if len(snap.Archive) == 0 {
		return nil, "", errors.New("案件尚无归档")
	}
	return append([]byte(nil), snap.Archive...), snap.ArchiveDigest, nil
}
