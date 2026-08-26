package domain

import (
	"fmt"
	"time"
)

func (c *Case) nextZone() *MuralZone {
	for i := range c.Zones {
		if c.Zones[i].TreatmentStatus != "completed" {
			return &c.Zones[i]
		}
	}
	return nil
}
func (c *Case) batchViolation(b TreatmentBatch) string {
	if !ValidDigest(b.EvidenceDigest) {
		return "evidence_missing"
	}
	if b.MethodCode != c.Plan.MethodCode {
		return "method_not_approved"
	}
	if b.DoseValue <= 0 || b.DoseValue > c.Plan.MaxDose {
		return "dose_exceeded"
	}
	if b.TemperatureC < c.Plan.MinTemperatureC || b.TemperatureC > c.Plan.MaxTemperatureC {
		return "temperature_out_of_range"
	}
	if b.HumidityPercent < c.Plan.MinHumidityPercent || b.HumidityPercent > c.Plan.MaxHumidityPercent {
		return "humidity_out_of_range"
	}
	return ""
}
func (c *Case) RecordBatch(b TreatmentBatch, now time.Time) (Event, error) {
	if err := gate(c, StatusTreating); err != nil {
		return Event{}, err
	}
	if b.BatchID == "" || b.OperatorID == "" || b.DoseUnit == "" {
		return Event{}, invalid("required", "batch", "批次标识、操作人和用量单位不能为空")
	}
	for _, x := range c.Batches {
		if x.BatchID == b.BatchID {
			return Event{}, invalid("duplicate_batch", "batch_id", "批次标识已存在")
		}
	}
	b.EvidenceDigest = NormalizeDigest(b.EvidenceDigest)
	if b.EvidenceDigest != "" {
		for _, x := range c.Batches {
			if NormalizeDigest(x.EvidenceDigest) == b.EvidenceDigest {
				return Event{}, invalid("duplicate_evidence_digest", "evidence_digest", "证据摘要已被案件内其他批次使用")
			}
		}
	}
	z, _ := c.Zone(b.ZoneID)
	if z == nil {
		return Event{}, invalid("zone", "zone_id", "分区不存在")
	}
	next := c.nextZone()
	if next == nil || next.ZoneID != b.ZoneID {
		return Event{}, invalid("zone_sequence", "zone_id", "必须按冻结的分区顺序处置")
	}
	if b.StartedAt.IsZero() || b.EndedAt.IsZero() || !b.EndedAt.After(b.StartedAt) {
		return Event{}, invalid("time", "ended_at", "操作结束时间必须晚于开始时间")
	}
	if b.EndedAt.After(now.Add(time.Minute)) {
		return Event{}, invalid("future", "ended_at", "结束时间不能在未来")
	}
	b.ConfirmedAt = now.UTC()
	reason := c.batchViolation(b)
	if reason != "" {
		b.Outcome = "paused"
		c.Batches = append(c.Batches, b)
		d := Deviation{DeviationID: fmt.Sprintf("dev-%d", c.Revision+1), SourceType: "batch", SourceID: b.BatchID, ReasonCode: reason, ObservedValue: fmt.Sprintf("dose=%.2f,temp=%.2f,rh=%.2f", b.DoseValue, b.TemperatureC, b.HumidityPercent), ResolutionStatus: "open"}
		c.Deviations = append(c.Deviations, d)
		c.Status = StatusPaused
		return c.appendEvent("batch_paused", b.OperatorID, now, map[string]string{"batch_id": b.BatchID, "reason": reason}), nil
	}
	b.Outcome = "confirmed"
	c.Batches = append(c.Batches, b)
	z.TreatmentStatus = "completed"
	all := c.nextZone() == nil
	if all {
		c.Status = StatusObserving
	}
	return c.appendEvent("batch_confirmed", b.OperatorID, now, map[string]any{"batch_id": b.BatchID, "zone_id": b.ZoneID, "all_completed": all}), nil
}
func (c *Case) AddDeviationDetails(id, containment, corrective, actor string, now time.Time) (Event, error) {
	if err := gate(c, StatusPaused, StatusCorrecting); err != nil {
		return Event{}, err
	}
	d := c.OpenDeviation()
	if d == nil || d.DeviationID != id {
		return Event{}, invalid("deviation", "deviation_id", "没有对应的开放偏差")
	}
	if containment == "" || corrective == "" {
		return Event{}, invalid("required", "corrective_action", "隔离措施和纠正动作不能为空")
	}
	d.ContainmentAction = containment
	d.CorrectiveAction = corrective
	c.Status = StatusCorrecting
	return c.appendEvent("correction_recorded", actor, now, map[string]string{"deviation_id": id}), nil
}
func (c *Case) ResolveDeviation(id string, temp, rh float64, actor string, now time.Time) (Event, error) {
	if err := gate(c, StatusCorrecting); err != nil {
		return Event{}, err
	}
	d := c.OpenDeviation()
	if d == nil || d.DeviationID != id {
		return Event{}, invalid("deviation", "deviation_id", "没有对应的开放偏差")
	}
	if d.ContainmentAction == "" || d.CorrectiveAction == "" {
		return Event{}, invalid("correction_missing", "deviation_id", "复测前必须登记隔离措施和纠正动作")
	}
	d.RetestTemperatureC = temp
	d.RetestHumidityPercent = rh
	if temp < c.Plan.MinTemperatureC || temp > c.Plan.MaxTemperatureC || rh < c.Plan.MinHumidityPercent || rh > c.Plan.MaxHumidityPercent {
		return Event{}, invalid("retest_failed", "retest", "复测仍未满足原方案环境阈值")
	}
	t := now.UTC()
	d.ResolvedAt = &t
	d.ResolutionStatus = "resolved"
	switch d.SourceType {
	case "observation":
		c.Status = StatusObserving
	case "acceptance":
		if c.ObservationsComplete() {
			c.Status = StatusPendingAcceptance
		} else {
			c.Status = StatusObserving
		}
	default:
		if c.nextZone() == nil {
			c.Status = StatusObserving
		} else {
			c.Status = StatusTreating
		}
	}
	return c.appendEvent("deviation_resolved", actor, now, map[string]any{"deviation_id": id, "temperature_c": temp, "humidity_percent": rh}), nil
}
