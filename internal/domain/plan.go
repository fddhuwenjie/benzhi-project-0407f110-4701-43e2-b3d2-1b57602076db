package domain

import (
	"sort"
	"strings"
	"time"
)

func allowedRisk(v string) bool { return v == "low" || v == "medium" || v == "high" }

func riskRank(v string) int {
	switch v {
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}

func maximumRisk(values ...string) string {
	result := ""
	for _, value := range values {
		if riskRank(value) > riskRank(result) {
			result = value
		}
	}
	return result
}

// AssessRisks 保留现有公开调用形式，并将简化等级解释为三项评定的一致结论。
func (c *Case) AssessRisks(risks map[string]string, actor string, now time.Time) (Event, error) {
	assessments := make([]RiskAssessment, 0, len(risks))
	for zoneID, level := range risks {
		assessments = append(assessments, RiskAssessment{ZoneID: zoneID, MaterialVulnerability: level, InfestationLevel: level, SpreadRisk: level})
	}
	return c.AssessRiskDetails(assessments, actor, now)
}

func (c *Case) AssessRiskDetails(assessments []RiskAssessment, actor string, now time.Time) (Event, error) {
	if err := gate(c, StatusBaselineFrozen); err != nil {
		return Event{}, err
	}
	if err := required(actor, "actor_id", "评定人"); err != nil {
		return Event{}, err
	}
	if len(assessments) != len(c.Zones) {
		return Event{}, invalid("incomplete_risk", "assessments", "必须评定全部分区风险")
	}
	byZone := make(map[string]RiskAssessment, len(assessments))
	for _, assessment := range assessments {
		if assessment.ZoneID == "" || byZone[assessment.ZoneID].ZoneID != "" {
			return Event{}, invalid("duplicate_risk_zone", "assessments", "风险评定的分区标识必须唯一")
		}
		if !allowedRisk(assessment.MaterialVulnerability) || !allowedRisk(assessment.InfestationLevel) || !allowedRisk(assessment.SpreadRisk) {
			return Event{}, invalid("risk_level", "assessments", "材料脆弱度、侵染等级和扩散风险只能为 low、medium 或 high")
		}
		byZone[assessment.ZoneID] = assessment
	}
	distribution := map[string]int{"low": 0, "medium": 0, "high": 0}
	highest := ""
	for i := range c.Zones {
		assessment, ok := byZone[c.Zones[i].ZoneID]
		if !ok {
			return Event{}, invalid("incomplete_risk", "assessments", "风险评定未覆盖分区 "+c.Zones[i].ZoneID)
		}
		level := maximumRisk(assessment.MaterialVulnerability, assessment.InfestationLevel, assessment.SpreadRisk)
		c.Zones[i].MaterialVulnerability = assessment.MaterialVulnerability
		c.Zones[i].InfestationLevel = assessment.InfestationLevel
		c.Zones[i].SpreadRisk = assessment.SpreadRisk
		c.Zones[i].RiskLevel = level
		distribution[level]++
		highest = maximumRisk(highest, level)
	}
	highestZones := []string{}
	for _, zone := range c.Zones {
		if zone.RiskLevel == highest {
			highestZones = append(highestZones, zone.ZoneID)
		}
	}
	sort.Strings(highestZones)
	summary := RiskSummary{Distribution: distribution, HighestRiskLevel: highest, HighestRiskZoneIDs: highestZones}
	summary.Digest = Digest(struct {
		Distribution       map[string]int `json:"distribution"`
		HighestRiskLevel   string         `json:"highest_risk_level"`
		HighestRiskZoneIDs []string       `json:"highest_risk_zone_ids"`
	}{summary.Distribution, summary.HighestRiskLevel, summary.HighestRiskZoneIDs})
	c.RiskSummary = &summary
	return c.appendEvent("risks_assessed", actor, now, summary), nil
}

func nonBlank(values []string) bool {
	if len(values) == 0 {
		return false
	}
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return false
		}
	}
	return true
}

func (c *Case) EvaluatePlan(p Plan) PlanSummary {
	result := PlanSummary{UnmetReasons: []string{}}
	if c.RiskSummary == nil || len(c.RiskSummary.HighestRiskZoneIDs) == 0 {
		result.UnmetReasons = append(result.UnmetReasons, "risk_assessment_incomplete")
	} else if contains(c.RiskSummary.HighestRiskZoneIDs, p.TestZoneID) {
		result.TestZoneMatchesRisk = true
	} else {
		result.UnmetReasons = append(result.UnmetReasons, "test_zone_not_highest_risk")
	}
	if p.MethodCode == "" || p.MaxDose <= 0 {
		result.UnmetReasons = append(result.UnmetReasons, "method_or_max_dose_invalid")
	}
	if p.MinTemperatureC >= p.MaxTemperatureC || p.MinHumidityPercent >= p.MaxHumidityPercent || p.MinHumidityPercent < 0 || p.MaxHumidityPercent > 100 {
		result.UnmetReasons = append(result.UnmetReasons, "environment_bounds_invalid")
	} else if c.Environment.TemperatureC < p.MinTemperatureC || c.Environment.TemperatureC > p.MaxTemperatureC || c.Environment.HumidityPercent < p.MinHumidityPercent || c.Environment.HumidityPercent > p.MaxHumidityPercent {
		result.UnmetReasons = append(result.UnmetReasons, "initial_environment_not_covered")
	} else {
		result.ThresholdsCoverStart = true
	}
	if p.MaxRecurrenceAreaCM2 < 0 {
		result.UnmetReasons = append(result.UnmetReasons, "recurrence_threshold_invalid")
	}
	if p.RequiredWindows < 2 || p.RequiredWindows > 12 {
		result.UnmetReasons = append(result.UnmetReasons, "required_windows_invalid")
	}
	if !nonBlank(p.ChemicalRestrictions) {
		result.UnmetReasons = append(result.UnmetReasons, "chemical_restrictions_missing")
	}
	if !nonBlank(p.StopConditions) {
		result.UnmetReasons = append(result.UnmetReasons, "stop_conditions_missing")
	}
	result.Digest = Digest(p)
	return result
}

func (c *Case) FreezePlan(p Plan, actor string, now time.Time) (Event, error) {
	if err := gate(c, StatusBaselineFrozen); err != nil {
		return Event{}, err
	}
	if p.ApproverID == "" || actor != p.ApproverID {
		return Event{}, invalid("approver", "approver_id", "指定审批人必须亲自冻结方案")
	}
	for _, zone := range c.Zones {
		if !allowedRisk(zone.RiskLevel) {
			return Event{}, invalid("risk_missing", "zones", "冻结方案前必须完成风险评定")
		}
	}
	if zone, _ := c.Zone(p.TestZoneID); zone == nil {
		return Event{}, invalid("test_zone", "test_zone_id", "试验区必须属于案件")
	}
	evaluation := c.EvaluatePlan(p)
	if len(evaluation.UnmetReasons) > 0 {
		return Event{}, invalid("plan_gate", "plan", "方案未满足冻结门禁: "+strings.Join(evaluation.UnmetReasons, ", "))
	}
	t := now.UTC()
	p.FrozenAt = &t
	evaluation.Digest = Digest(p)
	c.Plan = &p
	c.PlanSummary = &evaluation
	c.PlanFrozenAt = &t
	c.Status = StatusPlanFrozen
	return c.appendEvent("plan_frozen", actor, now, map[string]any{"risk_summary": c.RiskSummary, "plan_summary": evaluation}), nil
}

func (c *Case) StartTreatment(actor string, now time.Time) (Event, error) {
	if err := gate(c, StatusPlanFrozen); err != nil {
		return Event{}, err
	}
	c.Status = StatusTreating
	return c.appendEvent("treatment_started", actor, now, nil), nil
}
