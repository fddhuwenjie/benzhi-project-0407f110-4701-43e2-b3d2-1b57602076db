package context_cancel_case_lock_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"muralwitness/internal/application"
	"muralwitness/internal/archive"
	"muralwitness/internal/domain"
	"muralwitness/internal/persistence"
)

type blockingClock struct {
	now     time.Time
	calls   atomic.Int32
	entered chan struct{}
	release chan struct{}
}

type observedContext struct {
	context.Context
	observed chan struct{}
	once     sync.Once
}

func (c *observedContext) Err() error {
	c.once.Do(func() { close(c.observed) })
	return c.Context.Err()
}

func (c *blockingClock) Now() time.Time {
	call := c.calls.Add(1)
	if call == 5 {
		close(c.entered)
		<-c.release
	}
	return c.now.Add(time.Duration(call) * time.Minute)
}

func mustResult(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestCanceledCommandDoesNotWaitForCaseLock(t *testing.T) {
	store, err := persistence.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	clock := &blockingClock{
		now:     time.Date(2026, 7, 8, 9, 0, 0, 0, time.UTC),
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	service := application.New(store, archive.NewBuilder(), clock)
	caseID := "case-context-lock"
	zoneID := "zone-context-lock"
	digest := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	_, err = service.Create(application.CreateCommand{
		Meta:        application.Meta{RequestID: "create-context-lock", ActorID: "engineer-01", Role: "engineer"},
		CaseID:      caseID,
		CaveName:    "取消传播测试洞窟",
		MuralName:   "取消传播测试壁画",
		Environment: domain.InitialEnvironment{TemperatureC: 20, HumidityPercent: 50},
		Zones: []domain.MuralZone{{
			ZoneID: zoneID, Label: "一区", MaterialClass: "颜料层", AffectedAreaCM2: 2,
			GrowthActivity: "active", ImageDigest: digest, SequenceNo: 1,
		}},
	})
	mustResult(t, err)
	_, err = service.FreezeBaseline(caseID, application.SimpleCommand{Meta: application.Meta{
		RequestID: "freeze-context-lock", ExpectedRevision: 1, ActorID: "engineer-01", Role: "engineer",
	}})
	mustResult(t, err)
	_, err = service.AssessRisks(caseID, application.RiskCommand{
		Meta:  application.Meta{RequestID: "risks-context-lock", ExpectedRevision: 2, ActorID: "engineer-01", Role: "engineer"},
		Risks: map[string]string{zoneID: "high"},
	})
	mustResult(t, err)
	_, err = service.FreezePlan(caseID, application.PlanCommand{
		Meta: application.Meta{RequestID: "plan-context-lock", ExpectedRevision: 3, ActorID: "approver-01", Role: "approver"},
		Plan: domain.Plan{
			TestZoneID: zoneID, MethodCode: "M1", MaxDose: 5,
			MinTemperatureC: 10, MaxTemperatureC: 30, MinHumidityPercent: 30, MaxHumidityPercent: 70,
			MaxRecurrenceAreaCM2: 1, RequiredWindows: 2, ChemicalRestrictions: []string{"限用"},
			StopConditions: []string{"越限"}, ApproverID: "approver-01",
		},
	})
	mustResult(t, err)

	firstDone := make(chan error, 1)
	go func() {
		_, firstErr := service.StartTreatmentContext(context.Background(), caseID, application.SimpleCommand{Meta: application.Meta{
			RequestID: "start-context-lock-1", ExpectedRevision: 4, ActorID: "operator-01", Role: "operator",
		}})
		firstDone <- firstErr
	}()
	<-clock.entered

	cancelable, cancel := context.WithCancel(context.Background())
	queued := &observedContext{Context: cancelable, observed: make(chan struct{})}
	secondDone := make(chan error, 1)
	go func() {
		_, secondErr := service.StartTreatmentContext(queued, caseID, application.SimpleCommand{Meta: application.Meta{
			RequestID: "start-context-lock-2", ExpectedRevision: 4, ActorID: "operator-02", Role: "operator",
		}})
		secondDone <- secondErr
	}()
	<-queued.observed
	cancel()
	err = <-secondDone
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("取消命令应立即返回 context.Canceled，实际为 %v", err)
	}
	close(clock.release)
	if err = <-firstDone; err != nil {
		t.Fatalf("首个命令不应失败: %v", err)
	}
}
