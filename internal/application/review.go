package application

import (
	"sort"
	"time"

	"muralwitness/internal/domain"
)

type ReviewSection struct {
	Name      string   `json:"name"`
	Complete  bool     `json:"complete"`
	FactCount int      `json:"fact_count"`
	Summary   string   `json:"summary"`
	GapCodes  []string `json:"gap_codes"`
}

type GapLocation struct {
	Code        string `json:"code"`
	Section     string `json:"section"`
	ReentryGate string `json:"reentry_gate"`
}

type ZoneRiskReview struct {
	ZoneID                string `json:"zone_id"`
	MaterialClass         string `json:"material_class"`
	GrowthActivity        string `json:"growth_activity"`
	MaterialVulnerability string `json:"material_vulnerability"`
	InfestationLevel      string `json:"infestation_level"`
	SpreadRisk            string `json:"spread_risk"`
	RiskLevel             string `json:"risk_level"`
}

type ReviewDossier struct {
	CaseID                string                    `json:"case_id"`
	Revision              int64                     `json:"revision"`
	Status                domain.Status             `json:"status"`
	ReadyForAcceptance    bool                      `json:"ready_for_acceptance"`
	PlanApproverID        string                    `json:"plan_approver_id,omitempty"`
	DisqualifiedReviewers []string                  `json:"disqualified_reviewers"`
	Sections              []ReviewSection           `json:"sections"`
	ZoneRisks             []ZoneRiskReview          `json:"zone_risks"`
	GapLocations          []GapLocation             `json:"gap_locations"`
	IntegrityFindings     []domain.IntegrityFinding `json:"integrity_findings"`
	GeneratedAt           time.Time                 `json:"generated_at"`
}

func (s *Service) Review(caseID string) (ReviewDossier, error) {
	s.reviewMu.RLock()
	if cached, ok := s.reviewCache[caseID]; ok {
		s.reviewMu.RUnlock()
		return cached, nil
	}
	s.reviewMu.RUnlock()

	snapshot, err := s.store.Load(caseID)
	if err != nil {
		return ReviewDossier{}, err
	}
	c := snapshot.Case
	dossier := ReviewDossier{
		CaseID:                c.CaseID,
		Revision:              c.Revision,
		Status:                c.Status,
		IntegrityFindings:     c.ValidateIntegrity(),
		GeneratedAt:           s.clock.Now(),
		DisqualifiedReviewers: c.Operators(),
	}
	if c.Plan != nil {
		dossier.PlanApproverID = c.Plan.ApproverID
		dossier.DisqualifiedReviewers = append(dossier.DisqualifiedReviewers, c.Plan.ApproverID)
	}
	sort.Strings(dossier.DisqualifiedReviewers)
	dossier.DisqualifiedReviewers = uniqueStrings(dossier.DisqualifiedReviewers)
	baseline := c.BaselinePreview()
	if c.BaselineSummary != nil {
		baseline = *c.BaselineSummary
	}
	baselineComplete := c.BaselineFrozenAt != nil && baseline.Complete
	riskComplete := baselineComplete
	for _, zone := range c.Zones {
		if zone.RiskLevel == "" {
			riskComplete = false
		}
		dossier.ZoneRisks = append(dossier.ZoneRisks, ZoneRiskReview{ZoneID: zone.ZoneID, MaterialClass: zone.MaterialClass, GrowthActivity: zone.GrowthActivity, MaterialVulnerability: zone.MaterialVulnerability, InfestationLevel: zone.InfestationLevel, SpreadRisk: zone.SpreadRisk, RiskLevel: zone.RiskLevel})
	}
	planComplete := c.PlanFrozenAt != nil && c.Plan != nil && c.PlanSummary != nil && c.PlanSummary.TestZoneMatchesRisk && c.PlanSummary.ThresholdsCoverStart && len(c.PlanSummary.UnmetReasons) == 0
	treatmentComplete := len(c.Zones) > 0 && c.Progress() == 100
	deviationsComplete := c.OpenDeviation() == nil
	observationsComplete := c.ObservationsComplete()
	dossier.Sections = []ReviewSection{
		{Name: "病害基线", Complete: baselineComplete, FactCount: len(c.Zones), Summary: "洞窟环境、菌斑面积和图像摘要；冻结摘要 " + baseline.FrozenDigest, GapCodes: []string{"baseline_incomplete"}},
		{Name: "风险与冻结方案", Complete: riskComplete && planComplete, FactCount: len(c.Zones), Summary: "材料脆弱度、侵染等级、扩散风险、试验区与环境阈值", GapCodes: []string{"plan_incomplete"}},
		{Name: "处置批次", Complete: treatmentComplete, FactCount: len(c.Batches), Summary: "逐区方法、用量、环境、时长和唯一证据", GapCodes: []string{"batch_evidence_missing"}},
		{Name: "偏差纠正", Complete: deviationsComplete, FactCount: len(c.Deviations), Summary: "隔离措施、纠正动作和原阈值复测结论", GapCodes: []string{"open_deviation"}},
		{Name: "复发观察", Complete: observationsComplete, FactCount: len(c.Windows), Summary: "保留失败历史，仅以各序号最新结果判断", GapCodes: []string{"observation_incomplete"}},
	}
	if len(c.Decisions) > 0 {
		last := c.Decisions[len(c.Decisions)-1]
		if last.Decision == "return" {
			for _, code := range last.GapCodes {
				section := domain.GapGate(code)
				dossier.GapLocations = append(dossier.GapLocations, GapLocation{Code: code, Section: section, ReentryGate: "record-correction"})
			}
		}
	}
	dossier.ReadyForAcceptance = len(dossier.IntegrityFindings) == 0
	for _, section := range dossier.Sections {
		if !section.Complete {
			dossier.ReadyForAcceptance = false
		}
	}
	if c.Status != domain.StatusPendingAcceptance && c.Status != domain.StatusAccepted && c.Status != domain.StatusArchived {
		dossier.ReadyForAcceptance = false
	}
	s.reviewMu.Lock()
	s.reviewCache[caseID] = dossier
	s.reviewMu.Unlock()
	return dossier, nil
}

// invalidateReview drops the cached review dossier for a case after a successful
// mutation so the next request rebuilds it from the latest snapshot.
func (s *Service) invalidateReview(caseID string) {
	s.reviewMu.Lock()
	delete(s.reviewCache, caseID)
	s.reviewMu.Unlock()
}

func uniqueStrings(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	out := values[:1]
	for _, value := range values[1:] {
		if value != out[len(out)-1] {
			out = append(out, value)
		}
	}
	return out
}
