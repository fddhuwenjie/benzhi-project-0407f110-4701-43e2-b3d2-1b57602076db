package idempotency_response_alias_test

import (
	"bytes"
	"testing"
	"time"

	"muralwitness/internal/application"
	"muralwitness/internal/archive"
	"muralwitness/internal/domain"
	"muralwitness/internal/persistence"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func TestIdempotencyReplayOwnsResponseBytes(t *testing.T) {
	store, err := persistence.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(store, archive.NewBuilder(), fixedClock{now: time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)})
	command := application.CreateCommand{
		Meta:        application.Meta{RequestID: "request-alias-001", ActorID: "engineer-a", Role: "engineer"},
		CaseID:      "case-alias-001",
		CaveName:    "第九洞",
		MuralName:   "东壁供养人",
		Environment: domain.InitialEnvironment{TemperatureC: 18, HumidityPercent: 55},
		Zones: []domain.MuralZone{{
			ZoneID: "zone-001", Label: "东壁一区", MaterialClass: "泥质地仗", AffectedAreaCM2: 12,
			GrowthActivity: "active", ImageDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", SequenceNo: 1,
		}},
	}
	replayCommand := command
	replayCommand.Zones = append([]domain.MuralZone(nil), command.Zones...)

	first, err := service.Create(command)
	if err != nil {
		t.Fatal(err)
	}
	want := append([]byte(nil), first.Body...)
	first.Body[0] = '!'

	replayed, err := service.Create(replayCommand)
	if err != nil {
		t.Fatal(err)
	}
	if !replayed.Replayed {
		t.Fatal("第二次调用没有走幂等重放")
	}
	if !bytes.Equal(replayed.Body, want) {
		t.Fatalf("幂等重放响应被调用方持有的字节污染: got=%q want=%q", replayed.Body, want)
	}
}
