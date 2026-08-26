package domain

import (
	"strings"
	"time"
)

func contains(v []string, s string) bool {
	for _, x := range v {
		if x == s {
			return true
		}
	}
	return false
}

var gapGateByCode = map[string]string{
	"baseline_incomplete":    "病害基线",
	"plan_incomplete":        "风险与冻结方案",
	"batch_evidence_missing": "处置批次",
	"open_deviation":         "偏差纠正",
	"observation_incomplete": "复发观察",
}

func GapGate(code string) string {
	if gate := gapGateByCode[code]; gate != "" {
		return gate
	}
	return "综合复核"
}

func (c *Case) DecideAcceptance(d AcceptanceDecision, now time.Time) (Event, error) {
	if err := gate(c, StatusPendingAcceptance); err != nil {
		return Event{}, err
	}
	if d.DecisionID == "" || d.ReviewerID == "" {
		return Event{}, invalid("required", "decision", "决定标识和验收人不能为空")
	}
	for _, existing := range c.Decisions {
		if existing.DecisionID == d.DecisionID {
			return Event{}, invalid("duplicate_decision", "decision_id", "验收决定标识已存在")
		}
	}
	if c.Plan != nil && d.ReviewerID == c.Plan.ApproverID {
		return Event{}, invalid("separation_of_duties", "reviewer_id", "验收人不能是方案审批人")
	}
	if contains(c.Operators(), d.ReviewerID) {
		return Event{}, invalid("separation_of_duties", "reviewer_id", "验收人不能参与现场实施")
	}
	if d.Decision != "accept" && d.Decision != "return" {
		return Event{}, invalid("decision", "decision", "决定只能为 accept 或 return")
	}
	if d.Decision == "return" && len(d.GapCodes) == 0 {
		return Event{}, invalid("gap_required", "gap_codes", "退回时必须给出结构化缺口")
	}
	for _, code := range d.GapCodes {
		if strings.TrimSpace(code) == "" {
			return Event{}, invalid("gap_invalid", "gap_codes", "缺口代码不能为空")
		}
	}
	if d.Decision == "accept" {
		if c.OpenDeviation() != nil {
			return Event{}, invalid("open_deviation", "deviations", "存在开放偏差，不能接受案件")
		}
		if !c.ObservationsComplete() {
			return Event{}, invalid("observation_incomplete", "windows", "所有观察窗口的最新结果必须按时通过")
		}
		if len(c.ValidateIntegrity()) > 0 {
			return Event{}, invalid("integrity_failed", "case", "案件完整性校验未通过")
		}
	}
	d.DecidedAt = now.UTC()
	d.EvidenceRootDigest = Digest(struct {
		Baseline *BaselineSummary    `json:"baseline"`
		Plan     *PlanSummary        `json:"plan"`
		Batches  []TreatmentBatch    `json:"batches"`
		Windows  []ObservationWindow `json:"windows"`
	}{c.BaselineSummary, c.PlanSummary, c.Batches, c.Windows})
	c.Decisions = append(c.Decisions, d)
	if d.Decision == "accept" {
		t := now.UTC()
		c.AcceptedAt = &t
		c.Status = StatusAccepted
	} else {
		c.Status = StatusCorrecting
		c.Deviations = append(c.Deviations, Deviation{DeviationID: "review-" + d.DecisionID, SourceType: "acceptance", SourceID: d.DecisionID, ReasonCode: d.GapCodes[0], ObservedValue: d.Comment, ResolutionStatus: "open"})
	}
	return c.appendEvent("acceptance_"+d.Decision, d.ReviewerID, now, map[string]any{"decision_id": d.DecisionID, "gap_codes": d.GapCodes}), nil
}
func (c *Case) Seal(digest, actor string, now time.Time) (Event, error) {
	if err := gate(c, StatusAccepted); err != nil {
		return Event{}, err
	}
	if !ValidDigest(digest) {
		return Event{}, invalid("digest", "archive_digest", "归档摘要无效")
	}
	if c.OpenDeviation() != nil || !c.ObservationsComplete() {
		return Event{}, invalid("terminal_gate", "case", "封存前必须关闭偏差且所有最新观察结果通过")
	}
	t := now.UTC()
	c.ArchiveDigest = digest
	c.ArchivedAt = &t
	c.Status = StatusArchived
	return c.appendEvent("case_archived", actor, now, map[string]string{"archive_digest": digest}), nil
}
