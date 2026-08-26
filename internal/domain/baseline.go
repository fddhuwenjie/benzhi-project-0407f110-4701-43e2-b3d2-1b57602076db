package domain

import (
	"sort"
	"strings"
	"time"
)

type CreateInput struct {
	CaseID      string             `json:"case_id"`
	CaveName    string             `json:"cave_name"`
	MuralName   string             `json:"mural_name"`
	Environment InitialEnvironment `json:"environment"`
	Zones       []MuralZone        `json:"zones"`
	CreatorID   string             `json:"creator_id"`
}

func NewCase(in CreateInput, now time.Time) (*Case, Event, error) {
	if err := required(in.CaseID, "case_id", "案件标识"); err != nil {
		return nil, Event{}, err
	}
	if err := required(in.CaveName, "cave_name", "洞窟名称"); err != nil {
		return nil, Event{}, err
	}
	if err := required(in.MuralName, "mural_name", "壁画名称"); err != nil {
		return nil, Event{}, err
	}
	if err := required(in.CreatorID, "creator_id", "创建人"); err != nil {
		return nil, Event{}, err
	}
	if in.Environment.TemperatureC < -20 || in.Environment.TemperatureC > 60 {
		return nil, Event{}, invalid("range", "environment.temperature_c", "初始温度超出合理范围")
	}
	if in.Environment.HumidityPercent <= 0 || in.Environment.HumidityPercent > 100 {
		return nil, Event{}, invalid("range", "environment.humidity_percent", "初始湿度必须在 0 到 100 之间")
	}
	if len(in.Zones) == 0 {
		return nil, Event{}, invalid("required", "zones", "至少登记一个壁画分区")
	}
	ids := map[string]bool{}
	seq := map[int]bool{}
	digests := map[string]bool{}
	for i := range in.Zones {
		z := &in.Zones[i]
		if strings.TrimSpace(z.ZoneID) == "" || strings.TrimSpace(z.Label) == "" || strings.TrimSpace(z.MaterialClass) == "" || strings.TrimSpace(z.GrowthActivity) == "" {
			return nil, Event{}, invalid("incomplete_zone", "zones", "分区标识、名称、材料和活性必须完整")
		}
		if z.AffectedAreaCM2 < 0 {
			return nil, Event{}, invalid("range", "affected_area_cm2", "菌斑面积不能为负")
		}
		if !ValidDigest(z.ImageDigest) {
			return nil, Event{}, invalid("digest", "image_digest", "图像摘要必须是 64 位十六进制 SHA-256")
		}
		z.ImageDigest = NormalizeDigest(z.ImageDigest)
		if digests[z.ImageDigest] {
			return nil, Event{}, invalid("duplicate_image_digest", "image_digest", "同一案件内分区图像摘要不能重复")
		}
		if ids[z.ZoneID] || seq[z.SequenceNo] || z.SequenceNo < 1 {
			return nil, Event{}, invalid("duplicate_zone", "zones", "分区标识和顺序必须唯一且为正数")
		}
		ids[z.ZoneID] = true
		seq[z.SequenceNo] = true
		digests[z.ImageDigest] = true
		z.TreatmentStatus = "pending"
	}
	sort.Slice(in.Zones, func(i, j int) bool { return in.Zones[i].SequenceNo < in.Zones[j].SequenceNo })
	for i, z := range in.Zones {
		if z.SequenceNo != i+1 {
			return nil, Event{}, invalid("sequence", "zones", "分区顺序必须从 1 连续编号")
		}
	}
	c := &Case{CaseID: in.CaseID, CaveName: in.CaveName, MuralName: in.MuralName, Status: StatusDraft, CreatedAt: now.UTC(), Environment: in.Environment, Zones: in.Zones, Batches: []TreatmentBatch{}, Deviations: []Deviation{}, Windows: []ObservationWindow{}, Decisions: []AcceptanceDecision{}, Events: []Event{}}
	e := c.appendEvent("case_created", in.CreatorID, now, map[string]any{"cave_name": c.CaveName, "zone_count": len(c.Zones)})
	return c, e, nil
}

type baselineZoneFact struct {
	ZoneID          string  `json:"zone_id"`
	Label           string  `json:"label"`
	MaterialClass   string  `json:"material_class"`
	AffectedAreaCM2 float64 `json:"affected_area_cm2"`
	GrowthActivity  string  `json:"growth_activity"`
	ImageDigest     string  `json:"image_digest"`
	SequenceNo      int     `json:"sequence_no"`
}

func (c *Case) BaselinePreview() BaselineSummary {
	summary := BaselineSummary{CannotFreezeReasons: []string{}}
	if c.CaveName == "" {
		summary.CannotFreezeReasons = append(summary.CannotFreezeReasons, "cave_name_missing")
	}
	if c.MuralName == "" {
		summary.CannotFreezeReasons = append(summary.CannotFreezeReasons, "mural_name_missing")
	}
	if c.Environment.TemperatureC < -20 || c.Environment.TemperatureC > 60 {
		summary.CannotFreezeReasons = append(summary.CannotFreezeReasons, "temperature_out_of_range")
	}
	if c.Environment.HumidityPercent <= 0 || c.Environment.HumidityPercent > 100 {
		summary.CannotFreezeReasons = append(summary.CannotFreezeReasons, "humidity_out_of_range")
	}
	facts := make([]baselineZoneFact, 0, len(c.Zones))
	seenDigests := map[string]bool{}
	for _, zone := range c.Zones {
		summary.TotalAffectedArea += zone.AffectedAreaCM2
		if zone.ZoneID == "" || zone.Label == "" || zone.MaterialClass == "" || zone.GrowthActivity == "" {
			summary.CannotFreezeReasons = append(summary.CannotFreezeReasons, "zone_material_or_activity_missing:"+zone.ZoneID)
		}
		if zone.AffectedAreaCM2 < 0 {
			summary.CannotFreezeReasons = append(summary.CannotFreezeReasons, "negative_area:"+zone.ZoneID)
		}
		digest := NormalizeDigest(zone.ImageDigest)
		if !ValidDigest(digest) {
			summary.CannotFreezeReasons = append(summary.CannotFreezeReasons, "image_digest_invalid:"+zone.ZoneID)
		} else if seenDigests[digest] {
			summary.CannotFreezeReasons = append(summary.CannotFreezeReasons, "image_digest_duplicate:"+zone.ZoneID)
		}
		seenDigests[digest] = true
		facts = append(facts, baselineZoneFact{ZoneID: zone.ZoneID, Label: zone.Label, MaterialClass: zone.MaterialClass, AffectedAreaCM2: zone.AffectedAreaCM2, GrowthActivity: zone.GrowthActivity, ImageDigest: digest, SequenceNo: zone.SequenceNo})
	}
	if len(facts) == 0 {
		summary.CannotFreezeReasons = append(summary.CannotFreezeReasons, "zones_missing")
	}
	sort.Slice(facts, func(i, j int) bool { return facts[i].SequenceNo < facts[j].SequenceNo })
	summary.EnvironmentDigest = Digest(c.Environment)
	summary.ZoneFactsDigest = Digest(facts)
	summary.FrozenDigest = Digest(struct {
		EnvironmentDigest string `json:"environment_digest"`
		ZoneFactsDigest   string `json:"zone_facts_digest"`
	}{summary.EnvironmentDigest, summary.ZoneFactsDigest})
	summary.Complete = len(summary.CannotFreezeReasons) == 0
	return summary
}

func (c *Case) FreezeBaseline(actor string, now time.Time) (Event, error) {
	if err := gate(c, StatusDraft); err != nil {
		return Event{}, err
	}
	if err := required(actor, "actor_id", "确认人"); err != nil {
		return Event{}, err
	}
	summary := c.BaselinePreview()
	if !summary.Complete {
		return Event{}, invalid("incomplete_baseline", "baseline", "基线资料存在不可冻结原因: "+strings.Join(summary.CannotFreezeReasons, ", "))
	}
	t := now.UTC()
	c.BaselineFrozenAt = &t
	c.BaselineSummary = &summary
	c.Status = StatusBaselineFrozen
	return c.appendEvent("baseline_frozen", actor, now, summary), nil
}
