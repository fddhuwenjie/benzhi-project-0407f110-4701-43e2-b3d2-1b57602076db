package listdescriptorexhaustion

import (
	"fmt"
	"os"
	"syscall"
	"testing"
	"time"

	"muralwitness/internal/domain"
	"muralwitness/internal/persistence"
)

func TestListDoesNotAccumulateSnapshotDescriptors(t *testing.T) {
	store, err := persistence.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 40; i++ {
		caseID := fmt.Sprintf("descriptor-case-%03d", i)
		imageDigest := fmt.Sprintf("%064x", i+1)
		c, event, createErr := domain.NewCase(domain.CreateInput{
			CaseID:      caseID,
			CaveName:    "测试洞窟",
			MuralName:   "测试壁画",
			CreatorID:   "engineer-1",
			Environment: domain.InitialEnvironment{TemperatureC: 20, HumidityPercent: 50},
			Zones: []domain.MuralZone{{
				ZoneID: "zone-1", Label: "一区", MaterialClass: "矿物颜料",
				AffectedAreaCM2: 1, GrowthActivity: "active", ImageDigest: imageDigest, SequenceNo: 1,
			}},
		}, now)
		if createErr != nil {
			t.Fatal(createErr)
		}
		record := persistence.IdempotencyRecord{
			RequestID: fmt.Sprintf("create-request-%03d", i), Fingerprint: caseID,
			StatusCode: 201, Body: []byte(`{}`), Revision: event.Revision, CreatedAt: now,
		}
		if _, createErr = store.Create(c, record); createErr != nil {
			t.Fatal(createErr)
		}
	}

	openDescriptors, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	var original syscall.Rlimit
	if err = syscall.Getrlimit(syscall.RLIMIT_NOFILE, &original); err != nil {
		t.Fatal(err)
	}
	reduced := original
	reduced.Cur = uint64(len(openDescriptors) + 12)
	if reduced.Cur >= original.Cur {
		t.Fatalf("测试需要可降低的文件描述符软限制，当前为 %d", original.Cur)
	}
	if err = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &reduced); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if restoreErr := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &original); restoreErr != nil {
			t.Errorf("恢复文件描述符限制失败: %v", restoreErr)
		}
	}()

	cases, err := store.List()
	if err != nil {
		t.Fatalf("案件列表应逐个释放快照描述符，不应耗尽进程额度: %v", err)
	}
	if len(cases) != 40 {
		t.Fatalf("案件列表数量错误: got %d want 40", len(cases))
	}
}
