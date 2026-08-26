package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

type Status string

const (
	StatusDraft             Status = "draft"
	StatusBaselineFrozen    Status = "baseline_frozen"
	StatusPlanFrozen        Status = "plan_frozen"
	StatusTreating          Status = "treating"
	StatusPaused            Status = "paused"
	StatusObserving         Status = "observing"
	StatusCorrecting        Status = "correcting"
	StatusPendingAcceptance Status = "pending_acceptance"
	StatusAccepted          Status = "accepted"
	StatusArchived          Status = "archived"
)

type InitialEnvironment struct {
	TemperatureC    float64 `json:"temperature_c"`
	HumidityPercent float64 `json:"humidity_percent"`
}
type MuralZone struct {
	ZoneID                string  `json:"zone_id"`
	Label                 string  `json:"label"`
	MaterialClass         string  `json:"material_class"`
	AffectedAreaCM2       float64 `json:"affected_area_cm2"`
	GrowthActivity        string  `json:"growth_activity"`
	ImageDigest           string  `json:"image_digest"`
	MaterialVulnerability string  `json:"material_vulnerability,omitempty"`
	InfestationLevel      string  `json:"infestation_level,omitempty"`
	SpreadRisk            string  `json:"spread_risk,omitempty"`
	RiskLevel             string  `json:"risk_level"`
	SequenceNo            int     `json:"sequence_no"`
	TreatmentStatus       string  `json:"treatment_status"`
}
type BaselineSummary struct {
	EnvironmentDigest   string   `json:"environment_digest"`
	ZoneFactsDigest     string   `json:"zone_facts_digest"`
	FrozenDigest        string   `json:"frozen_digest"`
	TotalAffectedArea   float64  `json:"total_affected_area_cm2"`
	Complete            bool     `json:"complete"`
	CannotFreezeReasons []string `json:"cannot_freeze_reasons"`
}
type RiskAssessment struct {
	ZoneID                string `json:"zone_id"`
	MaterialVulnerability string `json:"material_vulnerability"`
	InfestationLevel      string `json:"infestation_level"`
	SpreadRisk            string `json:"spread_risk"`
}
type RiskSummary struct {
	Distribution       map[string]int `json:"distribution"`
	HighestRiskLevel   string         `json:"highest_risk_level"`
	HighestRiskZoneIDs []string       `json:"highest_risk_zone_ids"`
	Digest             string         `json:"digest"`
}
type PlanSummary struct {
	Digest               string   `json:"digest"`
	TestZoneMatchesRisk  bool     `json:"test_zone_matches_highest_risk"`
	ThresholdsCoverStart bool     `json:"thresholds_cover_initial_environment"`
	UnmetReasons         []string `json:"unmet_reasons"`
}
type Plan struct {
	TestZoneID           string     `json:"test_zone_id"`
	MethodCode           string     `json:"method_code"`
	MaxDose              float64    `json:"max_dose"`
	MinTemperatureC      float64    `json:"min_temperature_c"`
	MaxTemperatureC      float64    `json:"max_temperature_c"`
	MinHumidityPercent   float64    `json:"min_humidity_percent"`
	MaxHumidityPercent   float64    `json:"max_humidity_percent"`
	MaxRecurrenceAreaCM2 float64    `json:"max_recurrence_area_cm2"`
	RequiredWindows      int        `json:"required_windows"`
	ChemicalRestrictions []string   `json:"chemical_restrictions"`
	StopConditions       []string   `json:"stop_conditions"`
	ApproverID           string     `json:"approver_id"`
	FrozenAt             *time.Time `json:"frozen_at,omitempty"`
}
type TreatmentBatch struct {
	BatchID         string    `json:"batch_id"`
	ZoneID          string    `json:"zone_id"`
	MethodCode      string    `json:"method_code"`
	StartedAt       time.Time `json:"started_at"`
	EndedAt         time.Time `json:"ended_at"`
	DoseValue       float64   `json:"dose_value"`
	DoseUnit        string    `json:"dose_unit"`
	TemperatureC    float64   `json:"temperature_c"`
	HumidityPercent float64   `json:"humidity_percent"`
	OperatorID      string    `json:"operator_id"`
	EvidenceDigest  string    `json:"evidence_digest"`
	ConfirmedAt     time.Time `json:"confirmed_at"`
	Outcome         string    `json:"outcome"`
}
type Deviation struct {
	DeviationID           string     `json:"deviation_id"`
	SourceType            string     `json:"source_type"`
	SourceID              string     `json:"source_id"`
	WindowOrdinal         int        `json:"window_ordinal,omitempty"`
	ReasonCode            string     `json:"reason_code"`
	ObservedValue         string     `json:"observed_value"`
	ContainmentAction     string     `json:"containment_action"`
	CorrectiveAction      string     `json:"corrective_action"`
	RetestTemperatureC    float64    `json:"retest_temperature_c"`
	RetestHumidityPercent float64    `json:"retest_humidity_percent"`
	ResolutionStatus      string     `json:"resolution_status"`
	ResolvedAt            *time.Time `json:"resolved_at,omitempty"`
}
type ObservationWindow struct {
	WindowID          string    `json:"window_id"`
	Ordinal           int       `json:"ordinal"`
	DueAt             time.Time `json:"due_at"`
	ObservedAt        time.Time `json:"observed_at"`
	RecurrenceAreaCM2 float64   `json:"recurrence_area_cm2"`
	ActivityResult    string    `json:"activity_result"`
	TemperatureC      float64   `json:"temperature_c"`
	HumidityPercent   float64   `json:"humidity_percent"`
	Outcome           string    `json:"outcome"`
	FailureReasons    []string  `json:"failure_reasons"`
	ReplacesWindowID  string    `json:"replaces_window_id,omitempty"`
}
type AcceptanceDecision struct {
	DecisionID         string    `json:"decision_id"`
	ReviewerID         string    `json:"reviewer_id"`
	Decision           string    `json:"decision"`
	GapCodes           []string  `json:"gap_codes"`
	Comment            string    `json:"comment"`
	EvidenceRootDigest string    `json:"evidence_root_digest"`
	DecidedAt          time.Time `json:"decided_at"`
}
type Event struct {
	Revision int64     `json:"revision"`
	Type     string    `json:"type"`
	At       time.Time `json:"at"`
	ActorID  string    `json:"actor_id"`
	Data     any       `json:"data,omitempty"`
}
type Case struct {
	CaseID           string               `json:"case_id"`
	CaveName         string               `json:"cave_name"`
	MuralName        string               `json:"mural_name"`
	Status           Status               `json:"status"`
	Revision         int64                `json:"revision"`
	CreatedAt        time.Time            `json:"created_at"`
	BaselineFrozenAt *time.Time           `json:"baseline_frozen_at,omitempty"`
	PlanFrozenAt     *time.Time           `json:"plan_frozen_at,omitempty"`
	AcceptedAt       *time.Time           `json:"accepted_at,omitempty"`
	ArchivedAt       *time.Time           `json:"archived_at,omitempty"`
	Environment      InitialEnvironment   `json:"environment"`
	Zones            []MuralZone          `json:"zones"`
	BaselineSummary  *BaselineSummary     `json:"baseline_summary,omitempty"`
	RiskSummary      *RiskSummary         `json:"risk_summary,omitempty"`
	PlanSummary      *PlanSummary         `json:"plan_summary,omitempty"`
	Plan             *Plan                `json:"plan,omitempty"`
	Batches          []TreatmentBatch     `json:"batches"`
	Deviations       []Deviation          `json:"deviations"`
	Windows          []ObservationWindow  `json:"windows"`
	Decisions        []AcceptanceDecision `json:"decisions"`
	ArchiveDigest    string               `json:"archive_digest,omitempty"`
	LastEventDigest  string               `json:"last_event_digest,omitempty"`
	Events           []Event              `json:"events"`
}

func NormalizeDigest(v string) string { return strings.ToLower(strings.TrimSpace(v)) }
func ValidDigest(v string) bool {
	v = NormalizeDigest(v)
	if len(v) != 64 {
		return false
	}
	_, e := hex.DecodeString(v)
	return e == nil
}
func Digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func (c *Case) Clone() *Case {
	b, _ := json.Marshal(c)
	var n Case
	_ = json.Unmarshal(b, &n)
	return &n
}
func (c *Case) Zone(id string) (*MuralZone, int) {
	for i := range c.Zones {
		if c.Zones[i].ZoneID == id {
			return &c.Zones[i], i
		}
	}
	return nil, -1
}
func (c *Case) OpenDeviation() *Deviation {
	for i := len(c.Deviations) - 1; i >= 0; i-- {
		if c.Deviations[i].ResolutionStatus != "resolved" {
			return &c.Deviations[i]
		}
	}
	return nil
}
func (c *Case) Progress() int {
	if len(c.Zones) == 0 {
		return 0
	}
	n := 0
	for _, z := range c.Zones {
		if z.TreatmentStatus == "completed" {
			n++
		}
	}
	return n * 100 / len(c.Zones)
}
func (c *Case) LatestWindows() map[int]ObservationWindow {
	latest := make(map[int]ObservationWindow, len(c.Windows))
	for _, window := range c.Windows {
		latest[window.Ordinal] = window
	}
	return latest
}
func (c *Case) PassedWindowCount() int {
	n := 0
	for _, window := range c.LatestWindows() {
		if window.Outcome == "passed" {
			n++
		}
	}
	return n
}
func (c *Case) ObservationsComplete() bool {
	if c.Plan == nil || c.Plan.RequiredWindows < 1 {
		return false
	}
	latest := c.LatestWindows()
	if len(latest) != c.Plan.RequiredWindows {
		return false
	}
	for ordinal := 1; ordinal <= c.Plan.RequiredWindows; ordinal++ {
		if latest[ordinal].Outcome != "passed" {
			return false
		}
	}
	return true
}
func (c *Case) Operators() []string {
	m := map[string]bool{}
	for _, b := range c.Batches {
		m[b.OperatorID] = true
	}
	a := make([]string, 0, len(m))
	for v := range m {
		a = append(a, v)
	}
	sort.Strings(a)
	return a
}
func (c *Case) appendEvent(kind, actor string, now time.Time, data any) Event {
	c.Revision++
	e := Event{Revision: c.Revision, Type: kind, At: now.UTC(), ActorID: actor, Data: data}
	c.Events = append(c.Events, e)
	return e
}
