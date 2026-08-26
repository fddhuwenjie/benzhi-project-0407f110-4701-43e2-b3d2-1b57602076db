package persistence

import (
	"os"
	"testing"
	"time"

	"muralwitness/internal/domain"
)

func TestRecoverTruncatesIncompleteTail(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	hash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	c, event, err := domain.NewCase(domain.CreateInput{CaseID: "recover-case", CaveName: "洞", MuralName: "画", CreatorID: "maker", Environment: domain.InitialEnvironment{TemperatureC: 20, HumidityPercent: 50}, Zones: []domain.MuralZone{{ZoneID: "z", Label: "区", MaterialClass: "颜料", AffectedAreaCM2: 1, GrowthActivity: "active", ImageDigest: hash, SequenceNo: 1}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	rec := IdempotencyRecord{RequestID: "request-001", Fingerprint: "f", StatusCode: 201, Body: []byte(`{}`), Revision: event.Revision, CreatedAt: now}
	if _, err = s.Create(c, rec); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(s.auditPath(c.CaseID), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte{0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if _, err = Open(dir); err != nil {
		t.Fatalf("不完整尾帧应可恢复: %v", err)
	}
	report, err := s.VerifyIntegrity(c.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Valid || report.AuditFrameCount != 1 {
		t.Fatalf("完整性报告异常: %+v", report)
	}
}

func TestIdempotencyConflict(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	hash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	c, e, err := domain.NewCase(domain.CreateInput{CaseID: "idem-case", CaveName: "洞", MuralName: "画", CreatorID: "maker", Environment: domain.InitialEnvironment{TemperatureC: 20, HumidityPercent: 50}, Zones: []domain.MuralZone{{ZoneID: "z", Label: "区", MaterialClass: "颜料", AffectedAreaCM2: 1, GrowthActivity: "active", ImageDigest: hash, SequenceNo: 1}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	rec := IdempotencyRecord{RequestID: "request-001", Fingerprint: "one", StatusCode: 201, Body: []byte(`{}`), Revision: e.Revision, CreatedAt: now}
	if _, err = s.Create(c, rec); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.Idempotency(c.CaseID, "request-001", "two"); err == nil {
		t.Fatal("同键异参应冲突")
	}
}
