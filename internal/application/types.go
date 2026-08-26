package application

import (
	"encoding/json"
	"time"

	"muralwitness/internal/domain"
)

type Meta struct {
	RequestID        string `json:"request_id"`
	ExpectedRevision int64  `json:"expected_revision"`
	ActorID          string `json:"actor_id"`
	Role             string `json:"role"`
}
type CommandResult struct {
	StatusCode int             `json:"-"`
	Body       json.RawMessage `json:"-"`
	Replayed   bool            `json:"-"`
}
type Projection struct {
	Case                    *domain.Case                     `json:"case"`
	ProgressPercent         int                              `json:"progress_percent"`
	NextActions             []string                         `json:"next_actions"`
	Integrity               map[string]string                `json:"integrity"`
	Statistics              domain.CaseStatistics            `json:"statistics"`
	Baseline                domain.BaselineSummary           `json:"baseline"`
	ZoneTreatmentStatistics []domain.ZoneTreatmentStatistics `json:"zone_treatment_statistics"`
	LatestObservations      []domain.ObservationWindow       `json:"latest_observations"`
}
type CreateCommand struct {
	Meta        Meta                      `json:"meta"`
	CaseID      string                    `json:"case_id"`
	CaveName    string                    `json:"cave_name"`
	MuralName   string                    `json:"mural_name"`
	Environment domain.InitialEnvironment `json:"environment"`
	Zones       []domain.MuralZone        `json:"zones"`
}
type RiskCommand struct {
	Meta        Meta                    `json:"meta"`
	Risks       map[string]string       `json:"risks,omitempty"`
	Assessments []domain.RiskAssessment `json:"assessments,omitempty"`
}
type PlanCommand struct {
	Meta Meta        `json:"meta"`
	Plan domain.Plan `json:"plan"`
}
type BatchCommand struct {
	Meta  Meta                  `json:"meta"`
	Batch domain.TreatmentBatch `json:"batch"`
}
type CorrectionCommand struct {
	Meta              Meta   `json:"meta"`
	DeviationID       string `json:"deviation_id"`
	ContainmentAction string `json:"containment_action"`
	CorrectiveAction  string `json:"corrective_action"`
}
type RetestCommand struct {
	Meta            Meta    `json:"meta"`
	DeviationID     string  `json:"deviation_id"`
	TemperatureC    float64 `json:"temperature_c"`
	HumidityPercent float64 `json:"humidity_percent"`
}
type ObservationCommand struct {
	Meta   Meta                     `json:"meta"`
	Window domain.ObservationWindow `json:"window"`
}
type AcceptanceCommand struct {
	Meta     Meta                      `json:"meta"`
	Decision domain.AcceptanceDecision `json:"decision"`
}
type SealCommand struct {
	Meta Meta `json:"meta"`
}
type SimpleCommand struct {
	Meta Meta `json:"meta"`
}
type Clock interface{ Now() time.Time }
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now().UTC() }
