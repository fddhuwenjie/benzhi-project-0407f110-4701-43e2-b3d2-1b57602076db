package domain

import (
	"testing"
	"time"
)

func testCase(t *testing.T) (*Case, time.Time) {
	t.Helper()
	now := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	hash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	c, _, err := NewCase(CreateInput{CaseID: "case-test", CaveName: "测试洞", MuralName: "测试壁画", CreatorID: "engineer", Environment: InitialEnvironment{TemperatureC: 20, HumidityPercent: 50}, Zones: []MuralZone{{ZoneID: "z1", Label: "一区", MaterialClass: "颜料层", AffectedAreaCM2: 2, GrowthActivity: "active", ImageDigest: hash, SequenceNo: 1}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.FreezeBaseline("engineer", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err = c.AssessRisks(map[string]string{"z1": "high"}, "engineer", now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	p := Plan{TestZoneID: "z1", MethodCode: "M1", MaxDose: 5, MinTemperatureC: 10, MaxTemperatureC: 30, MinHumidityPercent: 30, MaxHumidityPercent: 70, MaxRecurrenceAreaCM2: 1, RequiredWindows: 2, ChemicalRestrictions: []string{"限用"}, StopConditions: []string{"越限"}, ApproverID: "approver"}
	if _, err = c.FreezePlan(p, "approver", now.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err = c.StartTreatment("operator", now.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	return c, now
}

func TestBatchViolationPausesAndRequiresPassingRetest(t *testing.T) {
	c, now := testCase(t)
	b := TreatmentBatch{BatchID: "b1", ZoneID: "z1", MethodCode: "M1", StartedAt: now, EndedAt: now.Add(time.Minute), DoseValue: 6, DoseUnit: "mL", TemperatureC: 20, HumidityPercent: 50, OperatorID: "operator", EvidenceDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	if _, err := c.RecordBatch(b, now.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if c.Status != StatusPaused || c.OpenDeviation() == nil {
		t.Fatalf("应自动暂停，实际 %s", c.Status)
	}
	id := c.OpenDeviation().DeviationID
	if _, err := c.AddDeviationDetails(id, "隔离", "调整剂量", "engineer", now.Add(6*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ResolveDeviation(id, 40, 50, "monitor", now.Add(7*time.Minute)); err == nil {
		t.Fatal("越限复测不应恢复")
	}
	if _, err := c.ResolveDeviation(id, 20, 50, "monitor", now.Add(8*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if c.Status != StatusTreating {
		t.Fatalf("应恢复处置，实际 %s", c.Status)
	}
}

func TestIndependentAcceptance(t *testing.T) {
	c, now := testCase(t)
	b := TreatmentBatch{BatchID: "b1", ZoneID: "z1", MethodCode: "M1", StartedAt: now, EndedAt: now.Add(time.Minute), DoseValue: 2, DoseUnit: "mL", TemperatureC: 20, HumidityPercent: 50, OperatorID: "operator", EvidenceDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	if _, err := c.RecordBatch(b, now.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		w := ObservationWindow{WindowID: string(rune('a' + i)), Ordinal: i, DueAt: now.Add(24 * time.Hour), ObservedAt: now.Add(time.Duration(i) * time.Hour), ActivityResult: "negative", TemperatureC: 20, HumidityPercent: 50, Outcome: ""}
		if _, err := c.RecordObservation(w, "monitor", now.Add(3*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.DecideAcceptance(AcceptanceDecision{DecisionID: "d1", ReviewerID: "operator", Decision: "accept"}, now.Add(4*time.Hour)); err == nil {
		t.Fatal("现场操作人不得验收")
	}
	if _, err := c.DecideAcceptance(AcceptanceDecision{DecisionID: "d2", ReviewerID: "reviewer", Decision: "accept"}, now.Add(4*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if c.Status != StatusAccepted {
		t.Fatalf("应已验收，实际 %s", c.Status)
	}
}

func TestBaselineRejectsDuplicateImageDigest(t *testing.T) {
	now := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	hash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	_, _, err := NewCase(CreateInput{CaseID: "duplicate-images", CaveName: "测试洞", MuralName: "测试壁画", CreatorID: "engineer", Environment: InitialEnvironment{TemperatureC: 20, HumidityPercent: 50}, Zones: []MuralZone{{ZoneID: "z1", Label: "一区", MaterialClass: "颜料层", AffectedAreaCM2: 2, GrowthActivity: "active", ImageDigest: hash, SequenceNo: 1}, {ZoneID: "z2", Label: "二区", MaterialClass: "地仗层", AffectedAreaCM2: 1, GrowthActivity: "active", ImageDigest: hash, SequenceNo: 2}}}, now)
	if err == nil {
		t.Fatal("重复图像摘要不应创建案件")
	}
}

func TestHighestRiskPlanAndBatchEvidenceGates(t *testing.T) {
	now := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	c, _, err := NewCase(CreateInput{CaseID: "risk-batch-gates", CaveName: "测试洞", MuralName: "测试壁画", CreatorID: "engineer", Environment: InitialEnvironment{TemperatureC: 20, HumidityPercent: 50}, Zones: []MuralZone{{ZoneID: "z1", Label: "一区", MaterialClass: "颜料层", AffectedAreaCM2: 2, GrowthActivity: "active", ImageDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", SequenceNo: 1}, {ZoneID: "z2", Label: "二区", MaterialClass: "地仗层", AffectedAreaCM2: 1, GrowthActivity: "active", ImageDigest: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", SequenceNo: 2}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.FreezeBaseline("engineer", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	assessments := []RiskAssessment{{ZoneID: "z1", MaterialVulnerability: "high", InfestationLevel: "high", SpreadRisk: "medium"}, {ZoneID: "z2", MaterialVulnerability: "medium", InfestationLevel: "medium", SpreadRisk: "low"}}
	if _, err = c.AssessRiskDetails(assessments, "engineer", now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	plan := Plan{TestZoneID: "z2", MethodCode: "M1", MaxDose: 5, MinTemperatureC: 10, MaxTemperatureC: 30, MinHumidityPercent: 30, MaxHumidityPercent: 70, MaxRecurrenceAreaCM2: 1, RequiredWindows: 2, ChemicalRestrictions: []string{"限用"}, StopConditions: []string{"越限"}, ApproverID: "approver"}
	if _, err = c.FreezePlan(plan, "approver", now.Add(3*time.Minute)); err == nil {
		t.Fatal("低风险试验区不应通过方案门禁")
	}
	plan.TestZoneID = "z1"
	if _, err = c.FreezePlan(plan, "approver", now.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err = c.StartTreatment("operator", now.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	evidence := "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	first := TreatmentBatch{BatchID: "b1", ZoneID: "z1", MethodCode: "M1", StartedAt: now, EndedAt: now.Add(time.Minute), DoseValue: 2, DoseUnit: "mL", TemperatureC: 20, HumidityPercent: 50, OperatorID: "operator", EvidenceDigest: evidence}
	if _, err = c.RecordBatch(first, now.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	revision, progress := c.Revision, c.Progress()
	second := first
	second.BatchID = "b2"
	second.ZoneID = "z2"
	if _, err = c.RecordBatch(second, now.Add(6*time.Minute)); err == nil {
		t.Fatal("重复批次证据不应被确认")
	}
	if c.Revision != revision || c.Progress() != progress || len(c.Batches) != 1 {
		t.Fatal("拒绝重复证据后案件统计不应改变")
	}
}

func TestFailedObservationCanBeReplacedAfterCorrection(t *testing.T) {
	c, now := testCase(t)
	batch := TreatmentBatch{BatchID: "b1", ZoneID: "z1", MethodCode: "M1", StartedAt: now, EndedAt: now.Add(time.Minute), DoseValue: 2, DoseUnit: "mL", TemperatureC: 20, HumidityPercent: 50, OperatorID: "operator", EvidenceDigest: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	if _, err := c.RecordBatch(batch, now.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	failed := ObservationWindow{WindowID: "window-failed", Ordinal: 1, DueAt: now.Add(24 * time.Hour), ObservedAt: now.Add(time.Hour), RecurrenceAreaCM2: 2, ActivityResult: "positive", TemperatureC: 20, HumidityPercent: 50}
	if _, err := c.RecordObservation(failed, "monitor", now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	deviationID := c.OpenDeviation().DeviationID
	if _, err := c.AddDeviationDetails(deviationID, "隔离", "降低复发并稳定环境", "engineer", now.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ResolveDeviation(deviationID, 20, 50, "monitor", now.Add(4*time.Hour)); err != nil {
		t.Fatal(err)
	}
	replacement := failed
	replacement.WindowID = "window-replacement"
	replacement.RecurrenceAreaCM2 = 0
	replacement.ActivityResult = "negative"
	if _, err := c.RecordObservation(replacement, "monitor", now.Add(5*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if len(c.Windows) != 2 || c.Windows[0].Outcome != "failed" || c.Windows[1].ReplacesWindowID != "window-failed" || c.PassedWindowCount() != 1 {
		t.Fatal("替换观察应保留失败历史并仅计算最新通过结果")
	}
}
