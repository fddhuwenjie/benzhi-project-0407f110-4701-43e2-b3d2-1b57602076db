package archive

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"muralwitness/internal/domain"
)

func framesFor(t *testing.T, events []domain.Event) ([]EventFrame, string) {
	t.Helper()
	frames := make([]EventFrame, 0, len(events))
	previous := ""
	for _, event := range events {
		payload, err := canonical(event)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		h.Write([]byte(previous))
		h.Write(payload)
		digest := hex.EncodeToString(h.Sum(nil))
		frames = append(frames, EventFrame{Revision: event.Revision, PreviousDigest: previous, Digest: digest, Payload: payload})
		previous = digest
	}
	return frames, previous
}

func acceptedCase(t *testing.T) (*domain.Case, time.Time) {
	t.Helper()
	now := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	c, _, err := domain.NewCase(domain.CreateInput{CaseID: "archive-case", CaveName: "测试洞", MuralName: "测试壁画", CreatorID: "engineer", Environment: domain.InitialEnvironment{TemperatureC: 20, HumidityPercent: 50}, Zones: []domain.MuralZone{{ZoneID: "z1", Label: "一区", MaterialClass: "颜料层", AffectedAreaCM2: 2, GrowthActivity: "active", ImageDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", SequenceNo: 1}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.FreezeBaseline("engineer", now.Add(time.Minute))
	if err == nil {
		_, err = c.AssessRisks(map[string]string{"z1": "high"}, "engineer", now.Add(2*time.Minute))
	}
	plan := domain.Plan{TestZoneID: "z1", MethodCode: "M1", MaxDose: 5, MinTemperatureC: 10, MaxTemperatureC: 30, MinHumidityPercent: 30, MaxHumidityPercent: 70, MaxRecurrenceAreaCM2: 1, RequiredWindows: 2, ChemicalRestrictions: []string{"限用"}, StopConditions: []string{"越限"}, ApproverID: "approver"}
	if err == nil {
		_, err = c.FreezePlan(plan, "approver", now.Add(3*time.Minute))
	}
	if err == nil {
		_, err = c.StartTreatment("operator", now.Add(4*time.Minute))
	}
	batch := domain.TreatmentBatch{BatchID: "b1", ZoneID: "z1", MethodCode: "M1", StartedAt: now, EndedAt: now.Add(time.Minute), DoseValue: 2, DoseUnit: "mL", TemperatureC: 20, HumidityPercent: 50, OperatorID: "operator", EvidenceDigest: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	if err == nil {
		_, err = c.RecordBatch(batch, now.Add(5*time.Minute))
	}
	for ordinal := 1; err == nil && ordinal <= 2; ordinal++ {
		window := domain.ObservationWindow{WindowID: "window-" + string(rune('0'+ordinal)), Ordinal: ordinal, DueAt: now.Add(24 * time.Hour), ObservedAt: now.Add(time.Duration(ordinal) * time.Hour), ActivityResult: "negative", TemperatureC: 20, HumidityPercent: 50}
		_, err = c.RecordObservation(window, "monitor", now.Add(3*time.Hour))
	}
	if err == nil {
		_, err = c.DecideAcceptance(domain.AcceptanceDecision{DecisionID: "decision-1", ReviewerID: "reviewer", Decision: "accept", Comment: "通过"}, now.Add(4*time.Hour))
	}
	if err != nil {
		t.Fatal(err)
	}
	return c, now
}

func TestVerificationReportsTamperedArchive(t *testing.T) {
	c, now := acceptedCase(t)
	frames, acceptedRoot := framesFor(t, c.Events)
	builder := NewBuilder()
	body, digest, err := builder.Build(c, acceptedRoot, frames)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Seal(digest, "archivist", now.Add(5*time.Hour)); err != nil {
		t.Fatal(err)
	}
	_, terminalRoot := framesFor(t, c.Events)
	valid, err := builder.Verify(body, c, terminalRoot, acceptedRoot)
	if err != nil || !valid.Valid {
		t.Fatalf("原始归档应通过校验: %+v %v", valid, err)
	}
	tampered := bytes.Replace(body, []byte("治理验收通过"), []byte("治理验收未通过"), 1)
	report, err := builder.Verify(tampered, c, terminalRoot, acceptedRoot)
	if err != nil {
		t.Fatal(err)
	}
	if report.Valid || len(report.MismatchReasons) == 0 {
		t.Fatal("篡改归档应返回具体摘要不一致报告")
	}
}
