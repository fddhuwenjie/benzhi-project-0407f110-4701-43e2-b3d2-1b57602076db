package durablesnapshotcache_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"muralwitness/internal/application"
	"muralwitness/internal/archive"
	"muralwitness/internal/domain"
	"muralwitness/internal/persistence"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func createCommand(caseID, requestID string) application.CreateCommand {
	return application.CreateCommand{
		Meta:   application.Meta{RequestID: requestID, ActorID: "engineer-cache", Role: "engineer"},
		CaseID: caseID, CaveName: "缓存测试洞窟", MuralName: "缓存测试壁画",
		Environment: domain.InitialEnvironment{TemperatureC: 20, HumidityPercent: 50},
		Zones: []domain.MuralZone{{
			ZoneID: "zone-cache", Label: "缓存测试区", MaterialClass: "颜料层",
			AffectedAreaCM2: 1, GrowthActivity: "active", SequenceNo: 1,
			ImageDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		}},
	}
}

func blockDirectory(t *testing.T, root, name string) func() {
	t.Helper()
	directory := filepath.Join(root, name)
	held := filepath.Join(root, name+"-held")
	if err := os.Rename(directory, held); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(directory, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := os.Remove(directory); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(held, directory); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSnapshotCachePublishesOnlyDurableState(t *testing.T) {
	now := time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
	t.Run("create failure", func(t *testing.T) {
		root := t.TempDir()
		store, err := persistence.Open(root)
		if err != nil {
			t.Fatal(err)
		}
		service := application.New(store, archive.NewBuilder(), fixedClock{now: now})
		restore := blockDirectory(t, root, "audit")
		if _, err = service.Create(createCommand("cache-create-case", "request-cache-create")); err == nil {
			t.Fatal("审计目录失效时创建必须失败")
		}
		restore()

		result, err := service.Create(createCommand("cache-create-case", "request-cache-create"))
		if err != nil {
			t.Fatalf("恢复目录后创建应正常提交: %v", err)
		}
		if result.Replayed {
			t.Error("失败创建的候选快照被缓存为幂等成功并重放")
		}
		cases, err := store.List()
		if err != nil {
			t.Fatal(err)
		}
		if len(cases) != 1 {
			t.Errorf("成功重试后磁盘应有 1 个案件，实际 %d", len(cases))
		}
	})

	t.Run("commit failure", func(t *testing.T) {
		root := t.TempDir()
		store, err := persistence.Open(root)
		if err != nil {
			t.Fatal(err)
		}
		service := application.New(store, archive.NewBuilder(), fixedClock{now: now})
		if _, err = service.Create(createCommand("cache-commit-case", "request-cache-setup")); err != nil {
			t.Fatal(err)
		}
		command := application.SimpleCommand{Meta: application.Meta{
			RequestID: "request-cache-freeze", ExpectedRevision: 1,
			ActorID: "engineer-cache", Role: "engineer",
		}}
		restore := blockDirectory(t, root, "audit")
		if _, err = service.FreezeBaseline("cache-commit-case", command); err == nil {
			t.Fatal("审计目录失效时提交必须失败")
		}
		restore()

		result, err := service.FreezeBaseline("cache-commit-case", command)
		if err != nil {
			t.Fatalf("恢复目录后提交应正常落盘: %v", err)
		}
		if result.Replayed {
			t.Error("失败提交的候选快照被缓存为幂等成功并重放")
		}
		reopened, err := persistence.Open(root)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := reopened.Load("cache-commit-case")
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.Case.Revision != 2 || snapshot.Case.Status != domain.StatusBaselineFrozen {
			t.Errorf("成功重试应持久化修订 2，实际 revision=%d status=%s", snapshot.Case.Revision, snapshot.Case.Status)
		}
	})
}
