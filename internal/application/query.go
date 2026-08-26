package application

import (
	"sort"

	"muralwitness/internal/domain"
	"muralwitness/internal/persistence"
)

type IntegrityView struct {
	Storage persistence.IntegrityReport `json:"storage"`
	Archive any                         `json:"archive,omitempty"`
}

func project(c *domain.Case) Projection {
	actions := map[domain.Status][]string{domain.StatusDraft: {"freeze-baseline"}, domain.StatusBaselineFrozen: {"assess-risks", "freeze-plan"}, domain.StatusPlanFrozen: {"start-treatment"}, domain.StatusTreating: {"record-batch"}, domain.StatusPaused: {"record-correction"}, domain.StatusObserving: {"record-observation"}, domain.StatusPendingAcceptance: {"acceptance"}, domain.StatusAccepted: {"seal"}, domain.StatusArchived: {"download-archive", "verify-archive"}}[c.Status]
	if c.Status == domain.StatusCorrecting {
		if deviation := c.OpenDeviation(); deviation != nil && deviation.ContainmentAction != "" && deviation.CorrectiveAction != "" {
			actions = []string{"retest"}
		} else {
			actions = []string{"record-correction"}
		}
	}
	baseline := c.BaselinePreview()
	if c.BaselineSummary != nil {
		baseline = *c.BaselineSummary
	}
	latestByOrdinal := c.LatestWindows()
	latest := make([]domain.ObservationWindow, 0, len(latestByOrdinal))
	for _, window := range latestByOrdinal {
		latest = append(latest, window)
	}
	sort.Slice(latest, func(i, j int) bool { return latest[i].Ordinal < latest[j].Ordinal })
	integrity := map[string]string{"archive_digest": c.ArchiveDigest, "last_event_digest": c.LastEventDigest, "baseline_digest": baseline.FrozenDigest}
	if c.RiskSummary != nil {
		integrity["risk_digest"] = c.RiskSummary.Digest
	}
	if c.PlanSummary != nil {
		integrity["plan_digest"] = c.PlanSummary.Digest
	}
	return Projection{Case: c.Clone(), ProgressPercent: c.Progress(), NextActions: actions, Integrity: integrity, Statistics: c.Statistics(), Baseline: baseline, ZoneTreatmentStatistics: c.ZoneTreatmentStatistics(), LatestObservations: latest}
}
func (s *Service) Get(caseID string) (Projection, error) {
	snap, err := s.store.Load(caseID)
	if err != nil {
		return Projection{}, err
	}
	root, err := s.store.EventRoot(caseID)
	if err != nil {
		return Projection{}, err
	}
	snap.Case.LastEventDigest = root
	p := project(snap.Case)
	p.Integrity["event_root_digest"] = root
	return p, nil
}
func (s *Service) List() ([]Projection, error) {
	cases, err := s.store.List()
	if err != nil {
		return nil, err
	}
	out := make([]Projection, 0, len(cases))
	for _, c := range cases {
		out = append(out, project(c))
	}
	return out, nil
}
func IsNotFound(err error) bool { _, ok := err.(*persistence.NotFound); return ok }

func (s *Service) Integrity(caseID string) (IntegrityView, error) {
	report, err := s.store.VerifyIntegrity(caseID)
	if err != nil {
		return IntegrityView{}, err
	}
	view := IntegrityView{Storage: report}
	if report.ArchiveDigest != "" {
		verification, err := s.VerifyArchive(caseID)
		if err != nil {
			return IntegrityView{}, err
		}
		view.Archive = verification
	}
	return view, nil
}
