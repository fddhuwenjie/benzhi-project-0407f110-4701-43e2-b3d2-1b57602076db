package domain

import (
	"fmt"
	"sort"
)

type IntegrityFinding struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type CaseStatistics struct {
	TotalAffectedAreaCM2 float64        `json:"total_affected_area_cm2"`
	CompletedZones       int            `json:"completed_zones"`
	OpenDeviations       int            `json:"open_deviations"`
	PassedWindows        int            `json:"passed_windows"`
	FailedWindows        int            `json:"failed_windows"`
	Operators            []string       `json:"operators"`
	EventsByType         map[string]int `json:"events_by_type"`
}

type ZoneTreatmentStatistics struct {
	ZoneID              string  `json:"zone_id"`
	ConfirmedBatchCount int     `json:"confirmed_batch_count"`
	CumulativeDose      float64 `json:"cumulative_dose"`
	DoseUnit            string  `json:"dose_unit,omitempty"`
	OperationMinutes    int     `json:"operation_minutes"`
}

func (c *Case) ZoneTreatmentStatistics() []ZoneTreatmentStatistics {
	byZone := make(map[string]*ZoneTreatmentStatistics, len(c.Zones))
	result := make([]ZoneTreatmentStatistics, len(c.Zones))
	for i, zone := range c.Zones {
		result[i].ZoneID = zone.ZoneID
		byZone[zone.ZoneID] = &result[i]
	}
	for _, batch := range c.Batches {
		if batch.Outcome != "confirmed" {
			continue
		}
		stats := byZone[batch.ZoneID]
		if stats == nil {
			continue
		}
		stats.ConfirmedBatchCount++
		stats.CumulativeDose += batch.DoseValue
		stats.DoseUnit = batch.DoseUnit
		stats.OperationMinutes += int(batch.EndedAt.Sub(batch.StartedAt).Minutes())
	}
	return result
}

func (c *Case) Statistics() CaseStatistics {
	stats := CaseStatistics{Operators: c.Operators(), EventsByType: map[string]int{}}
	for _, zone := range c.Zones {
		stats.TotalAffectedAreaCM2 += zone.AffectedAreaCM2
		if zone.TreatmentStatus == "completed" {
			stats.CompletedZones++
		}
	}
	for _, deviation := range c.Deviations {
		if deviation.ResolutionStatus != "resolved" {
			stats.OpenDeviations++
		}
	}
	for _, window := range c.LatestWindows() {
		switch window.Outcome {
		case "passed":
			stats.PassedWindows++
		case "failed":
			stats.FailedWindows++
		}
	}
	for _, event := range c.Events {
		stats.EventsByType[event.Type]++
	}
	return stats
}

func (c *Case) ValidateIntegrity() []IntegrityFinding {
	findings := make([]IntegrityFinding, 0)
	add := func(code, message string) {
		findings = append(findings, IntegrityFinding{Code: code, Message: message})
	}
	if c.CaseID == "" || c.CaveName == "" || c.MuralName == "" {
		add("identity_incomplete", "案件身份字段不完整")
	}
	if c.Revision != int64(len(c.Events)) {
		add("revision_mismatch", "案件修订与领域事件数量不一致")
	}
	for i, event := range c.Events {
		if event.Revision != int64(i+1) {
			add("event_revision_gap", fmt.Sprintf("第 %d 个领域事件修订不连续", i+1))
		}
		if event.Type == "" || event.ActorID == "" || event.At.IsZero() {
			add("event_incomplete", fmt.Sprintf("修订 %d 的事件事实不完整", event.Revision))
		}
	}
	zoneIDs := map[string]bool{}
	imageDigests := map[string]bool{}
	sequences := make([]int, 0, len(c.Zones))
	for _, zone := range c.Zones {
		if zoneIDs[zone.ZoneID] {
			add("duplicate_zone", "发现重复分区标识 "+zone.ZoneID)
		}
		zoneIDs[zone.ZoneID] = true
		sequences = append(sequences, zone.SequenceNo)
		if !ValidDigest(zone.ImageDigest) {
			add("baseline_digest_invalid", "分区 "+zone.ZoneID+" 的图像摘要无效")
		}
		if imageDigests[NormalizeDigest(zone.ImageDigest)] {
			add("duplicate_image_digest", "发现重复分区图像摘要")
		}
		imageDigests[NormalizeDigest(zone.ImageDigest)] = true
		if zone.AffectedAreaCM2 < 0 {
			add("baseline_area_invalid", "分区 "+zone.ZoneID+" 的菌斑面积为负数")
		}
	}
	sort.Ints(sequences)
	for i, sequence := range sequences {
		if sequence != i+1 {
			add("zone_sequence_gap", "分区顺序不连续")
			break
		}
	}
	batchIDs := map[string]bool{}
	evidenceDigests := map[string]bool{}
	completedZones := map[string]bool{}
	for _, batch := range c.Batches {
		if batchIDs[batch.BatchID] {
			add("duplicate_batch", "发现重复批次标识 "+batch.BatchID)
		}
		batchIDs[batch.BatchID] = true
		if batch.EvidenceDigest != "" {
			if evidenceDigests[NormalizeDigest(batch.EvidenceDigest)] {
				add("duplicate_batch_evidence", "批次 "+batch.BatchID+" 重复使用证据摘要")
			}
			evidenceDigests[NormalizeDigest(batch.EvidenceDigest)] = true
		}
		if !zoneIDs[batch.ZoneID] {
			add("orphan_batch", "批次 "+batch.BatchID+" 指向未知分区")
		}
		if batch.OperatorID == "" || batch.ConfirmedAt.IsZero() {
			add("batch_incomplete", "批次 "+batch.BatchID+" 缺少确认身份或时间")
		}
		if batch.EndedAt.Before(batch.StartedAt) {
			add("batch_time_invalid", "批次 "+batch.BatchID+" 的操作时段无效")
		}
		if batch.Outcome != "confirmed" && batch.Outcome != "paused" {
			add("batch_outcome_invalid", "批次 "+batch.BatchID+" 的结果无效")
		}
		if batch.Outcome == "confirmed" {
			if !ValidDigest(batch.EvidenceDigest) || batch.DoseUnit == "" {
				add("confirmed_batch_incomplete", "确认批次 "+batch.BatchID+" 缺少证据或用量单位")
			}
			completedZones[batch.ZoneID] = true
		}
	}
	for _, zone := range c.Zones {
		if zone.TreatmentStatus == "completed" && !completedZones[zone.ZoneID] {
			add("completion_without_batch", "分区 "+zone.ZoneID+" 完成但缺少批次")
		}
	}
	deviationIDs := map[string]bool{}
	for _, deviation := range c.Deviations {
		if deviationIDs[deviation.DeviationID] {
			add("duplicate_deviation", "发现重复偏差标识 "+deviation.DeviationID)
		}
		deviationIDs[deviation.DeviationID] = true
		if deviation.ResolutionStatus == "resolved" {
			if deviation.ResolvedAt == nil || deviation.CorrectiveAction == "" {
				add("resolution_incomplete", "偏差 "+deviation.DeviationID+" 的解决事实不完整")
			}
		}
	}
	windowIDs := map[string]bool{}
	latest := c.LatestWindows()
	for _, window := range c.Windows {
		if windowIDs[window.WindowID] {
			add("duplicate_window", "发现重复观察窗口标识 "+window.WindowID)
		}
		windowIDs[window.WindowID] = true
		if window.Ordinal < 1 || (c.Plan != nil && window.Ordinal > c.Plan.RequiredWindows) {
			add("observation_ordinal_invalid", "观察窗口 "+window.WindowID+" 的顺序无效")
		}
		if window.Outcome == "passed" && window.ObservedAt.After(window.DueAt) {
			add("passed_observation_late", "通过窗口 "+window.WindowID+" 超过截止时间")
		}
	}
	for ordinal := 1; c.Plan != nil && ordinal <= c.Plan.RequiredWindows; ordinal++ {
		if window, ok := latest[ordinal]; ok && window.Outcome == "passed" && len(window.FailureReasons) > 0 {
			add("passed_observation_has_failures", "通过窗口 "+window.WindowID+" 仍包含失败原因")
		}
	}
	if c.BaselineFrozenAt != nil && (c.BaselineSummary == nil || !c.BaselineSummary.Complete || !ValidDigest(c.BaselineSummary.FrozenDigest)) {
		add("baseline_summary_missing", "冻结基线缺少完整确定性摘要")
	}
	if c.PlanFrozenAt != nil && c.Plan == nil {
		add("plan_missing", "方案冻结时间存在但方案事实缺失")
	}
	if c.PlanFrozenAt != nil && (c.RiskSummary == nil || c.PlanSummary == nil || len(c.PlanSummary.UnmetReasons) > 0) {
		add("plan_summary_missing", "冻结方案缺少合规的风险或方案摘要")
	}
	if (c.Status == StatusAccepted || c.Status == StatusArchived) && !c.ObservationsComplete() {
		add("terminal_observation_incomplete", "终局案件的最新观察窗口不完整")
	}
	if c.Status == StatusArchived {
		if c.ArchivedAt == nil || !ValidDigest(c.ArchiveDigest) {
			add("archive_incomplete", "封存案件缺少有效归档摘要或封存时间")
		}
		if c.AcceptedAt == nil {
			add("acceptance_missing", "封存案件缺少验收时间")
		}
	}
	return findings
}
