package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"muralwitness/internal/archive"
	"muralwitness/internal/domain"
	"muralwitness/internal/persistence"
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{5,127}$`)

type Service struct {
	store   *persistence.Store
	archive *archive.Builder
	clock   Clock
	exec    *keyedExecutor
}

func New(store *persistence.Store, builder *archive.Builder, clock Clock) *Service {
	if clock == nil {
		clock = RealClock{}
	}
	return &Service{store: store, archive: builder, clock: clock, exec: newKeyedExecutor(256)}
}
func fingerprint(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func validateMeta(m Meta, creation bool) error {
	if !idPattern.MatchString(m.RequestID) {
		return &RequestError{Field: "request_id", Message: "request_id 格式无效，至少 6 个安全字符"}
	}
	if m.ActorID == "" {
		return &RequestError{Field: "actor_id", Message: "actor_id 不能为空"}
	}
	if m.Role == "" {
		return &RequestError{Field: "role", Message: "role 不能为空"}
	}
	if creation && m.ExpectedRevision != 0 {
		return &RequestError{Field: "expected_revision", Message: "创建案件的 expected_revision 必须为 0"}
	}
	if !creation && m.ExpectedRevision < 1 {
		return &RequestError{Field: "expected_revision", Message: "expected_revision 必须为正数"}
	}
	return nil
}

func authorize(meta Meta, roles ...string) error {
	for _, role := range roles {
		if meta.Role == role {
			return nil
		}
	}
	return &RequestError{Field: "role", Message: "当前角色无权执行该门禁操作"}
}
func response(c *domain.Case, replayed bool) (CommandResult, error) {
	p := project(c)
	body, err := json.Marshal(p)
	return CommandResult{StatusCode: 200, Body: body, Replayed: replayed}, err
}
func (s *Service) Create(cmd CreateCommand) (CommandResult, error) {
	if err := validateMeta(cmd.Meta, true); err != nil {
		return CommandResult{}, err
	}
	if err := authorize(cmd.Meta, "engineer"); err != nil {
		return CommandResult{}, err
	}
	release, err := s.exec.acquire(cmd.CaseID)
	if err != nil {
		return CommandResult{}, err
	}
	defer release()
	fp := fingerprint(cmd)
	if old, ok, e := s.store.Idempotency(cmd.CaseID, cmd.Meta.RequestID, fp); e == nil && ok {
		return CommandResult{StatusCode: old.StatusCode, Body: old.Body, Replayed: true}, nil
	} else if e != nil {
		var nf *persistence.NotFound
		if !errors.As(e, &nf) {
			return CommandResult{}, e
		}
	}
	now := s.clock.Now()
	c, event, err := domain.NewCase(domain.CreateInput{CaseID: cmd.CaseID, CaveName: cmd.CaveName, MuralName: cmd.MuralName, Environment: cmd.Environment, Zones: cmd.Zones, CreatorID: cmd.Meta.ActorID}, now)
	if err != nil {
		return CommandResult{}, err
	}
	res, err := response(c, false)
	if err != nil {
		return CommandResult{}, err
	}
	rec := persistence.IdempotencyRecord{RequestID: cmd.Meta.RequestID, Fingerprint: fp, StatusCode: 201, Body: res.Body, Revision: event.Revision, CreatedAt: now}
	if _, err = s.store.Create(c, rec); err != nil {
		return CommandResult{}, err
	}
	res.StatusCode = 201
	return res, nil
}

type mutation func(*domain.Case, time.Time) (domain.Event, error)

type commandOutcome struct {
	result CommandResult
	err    error
}

func runCommandContext(ctx context.Context, command func() (CommandResult, error)) (CommandResult, error) {
	done := make(chan commandOutcome, 1)
	go func() {
		result, err := command()
		done <- commandOutcome{result: result, err: err}
	}()
	select {
	case <-ctx.Done():
		return CommandResult{}, ctx.Err()
	case outcome := <-done:
		return outcome.result, outcome.err
	}
}

func (s *Service) execute(caseID string, meta Meta, command any, fn mutation) (CommandResult, error) {
	if err := validateMeta(meta, false); err != nil {
		return CommandResult{}, err
	}
	release, err := s.exec.acquire(caseID)
	if err != nil {
		return CommandResult{}, err
	}
	defer release()
	fp := fingerprint(command)
	if old, ok, err := s.store.Idempotency(caseID, meta.RequestID, fp); err != nil {
		return CommandResult{}, err
	} else if ok {
		return CommandResult{StatusCode: old.StatusCode, Body: old.Body, Replayed: true}, nil
	}
	snap, err := s.store.Load(caseID)
	if err != nil {
		return CommandResult{}, err
	}
	if snap.Case.Revision != meta.ExpectedRevision {
		return CommandResult{}, &RevisionConflict{Expected: meta.ExpectedRevision, Actual: snap.Case.Revision}
	}
	c := snap.Case.Clone()
	now := s.clock.Now()
	event, err := fn(c, now)
	if err != nil {
		return CommandResult{}, err
	}
	res, err := response(c, false)
	if err != nil {
		return CommandResult{}, err
	}
	rec := persistence.IdempotencyRecord{RequestID: meta.RequestID, Fingerprint: fp, StatusCode: 200, Body: res.Body, Revision: c.Revision, CreatedAt: now}
	if err = s.store.Commit(c, event, rec, nil, ""); err != nil {
		return CommandResult{}, err
	}
	return res, nil
}
func (s *Service) FreezeBaseline(caseID string, cmd SimpleCommand) (CommandResult, error) {
	if err := authorize(cmd.Meta, "engineer"); err != nil {
		return CommandResult{}, err
	}
	return s.execute(caseID, cmd.Meta, cmd, func(c *domain.Case, n time.Time) (domain.Event, error) { return c.FreezeBaseline(cmd.Meta.ActorID, n) })
}
func (s *Service) FreezeBaselineContext(ctx context.Context, caseID string, cmd SimpleCommand) (CommandResult, error) {
	return runCommandContext(ctx, func() (CommandResult, error) {
		return s.FreezeBaseline(caseID, cmd)
	})
}
func (s *Service) AssessRisks(caseID string, cmd RiskCommand) (CommandResult, error) {
	if err := authorize(cmd.Meta, "engineer"); err != nil {
		return CommandResult{}, err
	}
	return s.execute(caseID, cmd.Meta, cmd, func(c *domain.Case, n time.Time) (domain.Event, error) {
		if len(cmd.Assessments) > 0 {
			return c.AssessRiskDetails(cmd.Assessments, cmd.Meta.ActorID, n)
		}
		return c.AssessRisks(cmd.Risks, cmd.Meta.ActorID, n)
	})
}
func (s *Service) FreezePlan(caseID string, cmd PlanCommand) (CommandResult, error) {
	if err := authorize(cmd.Meta, "approver"); err != nil {
		return CommandResult{}, err
	}
	return s.execute(caseID, cmd.Meta, cmd, func(c *domain.Case, n time.Time) (domain.Event, error) {
		return c.FreezePlan(cmd.Plan, cmd.Meta.ActorID, n)
	})
}
func (s *Service) StartTreatment(caseID string, cmd SimpleCommand) (CommandResult, error) {
	if err := authorize(cmd.Meta, "engineer", "operator"); err != nil {
		return CommandResult{}, err
	}
	return s.execute(caseID, cmd.Meta, cmd, func(c *domain.Case, n time.Time) (domain.Event, error) { return c.StartTreatment(cmd.Meta.ActorID, n) })
}
func (s *Service) RecordBatch(caseID string, cmd BatchCommand) (CommandResult, error) {
	if err := authorize(cmd.Meta, "operator"); err != nil {
		return CommandResult{}, err
	}
	return s.execute(caseID, cmd.Meta, cmd, func(c *domain.Case, n time.Time) (domain.Event, error) {
		cmd.Batch.OperatorID = cmd.Meta.ActorID
		return c.RecordBatch(cmd.Batch, n)
	})
}
func (s *Service) Correct(caseID string, cmd CorrectionCommand) (CommandResult, error) {
	if err := authorize(cmd.Meta, "engineer"); err != nil {
		return CommandResult{}, err
	}
	return s.execute(caseID, cmd.Meta, cmd, func(c *domain.Case, n time.Time) (domain.Event, error) {
		return c.AddDeviationDetails(cmd.DeviationID, cmd.ContainmentAction, cmd.CorrectiveAction, cmd.Meta.ActorID, n)
	})
}
func (s *Service) Retest(caseID string, cmd RetestCommand) (CommandResult, error) {
	if err := authorize(cmd.Meta, "monitor"); err != nil {
		return CommandResult{}, err
	}
	return s.execute(caseID, cmd.Meta, cmd, func(c *domain.Case, n time.Time) (domain.Event, error) {
		return c.ResolveDeviation(cmd.DeviationID, cmd.TemperatureC, cmd.HumidityPercent, cmd.Meta.ActorID, n)
	})
}
func (s *Service) Observe(caseID string, cmd ObservationCommand) (CommandResult, error) {
	if err := authorize(cmd.Meta, "monitor"); err != nil {
		return CommandResult{}, err
	}
	return s.execute(caseID, cmd.Meta, cmd, func(c *domain.Case, n time.Time) (domain.Event, error) {
		return c.RecordObservation(cmd.Window, cmd.Meta.ActorID, n)
	})
}
func (s *Service) Accept(caseID string, cmd AcceptanceCommand) (CommandResult, error) {
	if err := authorize(cmd.Meta, "reviewer"); err != nil {
		return CommandResult{}, err
	}
	return s.execute(caseID, cmd.Meta, cmd, func(c *domain.Case, n time.Time) (domain.Event, error) {
		cmd.Decision.ReviewerID = cmd.Meta.ActorID
		return c.DecideAcceptance(cmd.Decision, n)
	})
}
