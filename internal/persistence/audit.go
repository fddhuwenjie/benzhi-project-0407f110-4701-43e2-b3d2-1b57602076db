package persistence

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"muralwitness/internal/domain"
)

const maxFrameSize = 4 << 20

func chainedDigest(previous string, payload []byte) string {
	h := sha256.New()
	h.Write([]byte(previous))
	h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}
func (s *Store) scanAuditUnlocked(id string, truncate bool) ([]AuditFrame, error) {
	path := s.auditPath(id)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	frames := []AuditFrame{}
	var offset int64
	previous := ""
	for {
		var head [4]byte
		_, er := io.ReadFull(r, head[:])
		if er == io.EOF {
			break
		}
		if er == io.ErrUnexpectedEOF {
			if truncate {
				if e := f.Truncate(offset); e != nil {
					return nil, e
				}
				break
			}
			return nil, &CorruptAudit{Reason: "尾部长度不完整"}
		}
		if er != nil {
			return nil, er
		}
		size := binary.BigEndian.Uint32(head[:])
		if size == 0 || size > maxFrameSize {
			return nil, &CorruptAudit{Reason: "事件帧长度无效"}
		}
		payload := make([]byte, size)
		if _, er = io.ReadFull(r, payload); er != nil {
			if (er == io.EOF || er == io.ErrUnexpectedEOF) && truncate {
				if e := f.Truncate(offset); e != nil {
					return nil, e
				}
				break
			}
			return nil, &CorruptAudit{Reason: "事件帧正文不完整"}
		}
		var frame AuditFrame
		if er = json.Unmarshal(payload, &frame); er != nil {
			return nil, &CorruptAudit{Reason: er.Error()}
		}
		if frame.Length != len(frame.Payload) || frame.PreviousDigest != previous || frame.Digest != chainedDigest(previous, frame.Payload) {
			return nil, &CorruptAudit{Reason: "摘要链不匹配"}
		}
		if frame.Revision != int64(len(frames)+1) {
			return nil, &CorruptAudit{Reason: "修订不连续"}
		}
		frames = append(frames, frame)
		previous = frame.Digest
		offset += int64(4 + size)
	}
	return frames, nil
}
func (s *Store) appendEventUnlocked(id string, e domain.Event) error {
	frames, err := s.scanAuditUnlocked(id, true)
	if err != nil {
		return err
	}
	previous := ""
	if len(frames) > 0 {
		previous = frames[len(frames)-1].Digest
	}
	if e.Revision != int64(len(frames)+1) {
		return fmt.Errorf("审计修订应为 %d，实际为 %d", len(frames)+1, e.Revision)
	}
	payload, err := canonicalJSON(e)
	if err != nil {
		return err
	}
	frame := AuditFrame{Length: len(payload), Revision: e.Revision, PreviousDigest: previous, Digest: chainedDigest(previous, payload), Payload: payload}
	body, err := canonicalJSON(frame)
	if err != nil {
		return err
	}
	if len(body) > maxFrameSize {
		return errors.New("事件帧过大")
	}
	f, err := s.auditWriterUnlocked(id)
	if err != nil {
		return err
	}
	var head [4]byte
	binary.BigEndian.PutUint32(head[:], uint32(len(body)))
	if _, err = f.Write(head[:]); err == nil {
		_, err = f.Write(body)
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		s.discardAuditWriterUnlocked()
		return err
	}
	return nil
}

func (s *Store) auditWriterUnlocked(id string) (*os.File, error) {
	if s.auditWriter != nil && s.auditWriterID == id {
		return s.auditWriter, nil
	}
	s.discardAuditWriterUnlocked()
	f, err := os.OpenFile(s.auditPath(id), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	s.auditWriterID = id
	s.auditWriter = f
	return f, nil
}

func (s *Store) discardAuditWriterUnlocked() {
	if s.auditWriter != nil {
		_ = s.auditWriter.Close()
	}
	s.auditWriter = nil
	s.auditWriterID = ""
}
func (s *Store) Audit(id string) ([]AuditFrame, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.scanAuditUnlocked(id, false)
}
func (s *Store) Recover() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	files, err := filepath.Glob(filepath.Join(s.root, "audit", "*.frames"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, path := range files {
		id := strings.TrimSuffix(filepath.Base(path), ".frames")
		frames, err := s.scanAuditUnlocked(id, true)
		if err != nil {
			return err
		}
		snap, err := s.loadUnlocked(id)
		if err != nil {
			var nf *NotFound
			if errors.As(err, &nf) {
				continue
			}
			return err
		}
		if int64(len(frames)) != snap.Case.Revision {
			return &CorruptAudit{Reason: id + " 的快照和审计修订不一致"}
		}
	}
	return nil
}
func (s *Store) List() ([]*domain.Case, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	paths, err := filepath.Glob(filepath.Join(s.root, "cases", "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	out := make([]*domain.Case, 0, len(paths))
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var snap Snapshot
		if err = json.Unmarshal(b, &snap); err != nil {
			return nil, err
		}
		out = append(out, snap.Case.Clone())
	}
	return out, nil
}
func (s *Store) EventRoot(id string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	frames, err := s.scanAuditUnlocked(id, false)
	if err != nil {
		return "", err
	}
	if len(frames) == 0 {
		return "", nil
	}
	return frames[len(frames)-1].Digest, nil
}

func (s *Store) EventRootAt(id string, revision int64) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	frames, err := s.scanAuditUnlocked(id, false)
	if err != nil {
		return "", err
	}
	if revision < 1 || revision > int64(len(frames)) {
		return "", fmt.Errorf("修订 %d 没有对应的事件根摘要", revision)
	}
	return frames[revision-1].Digest, nil
}
