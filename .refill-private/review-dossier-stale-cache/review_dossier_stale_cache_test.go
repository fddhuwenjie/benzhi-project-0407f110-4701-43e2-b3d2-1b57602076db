package review_dossier_stale_cache_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"muralwitness/internal/application"
	"muralwitness/internal/archive"
	"muralwitness/internal/domain"
	"muralwitness/internal/persistence"
	"muralwitness/internal/web"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func postJSON(t *testing.T, client *http.Client, url string, body any, want int) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("POST %s 返回 %d，期望 %d", url, resp.StatusCode, want)
	}
}

func getReview(t *testing.T, client *http.Client, url string) application.ReviewDossier {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s 返回 %d", url, resp.StatusCode)
	}
	var dossier application.ReviewDossier
	if err := json.NewDecoder(resp.Body).Decode(&dossier); err != nil {
		t.Fatal(err)
	}
	return dossier
}

func TestReviewDossierTracksCommittedRevision(t *testing.T) {
	store, err := persistence.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC)
	app := application.New(store, archive.NewBuilder(), fixedClock{now: now})
	server := httptest.NewServer(web.New(app).Handler())
	defer server.Close()

	caseID := "review-cache-case"
	create := application.CreateCommand{
		Meta:        application.Meta{RequestID: "create-review-cache", ActorID: "engineer-1", Role: "engineer"},
		CaseID:      caseID,
		CaveName:    "第九洞",
		MuralName:   "北壁供养人",
		Environment: domain.InitialEnvironment{TemperatureC: 20, HumidityPercent: 50},
		Zones: []domain.MuralZone{{
			ZoneID: "zone-1", Label: "试验区", MaterialClass: "矿物颜料", AffectedAreaCM2: 8,
			GrowthActivity: "active", ImageDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", SequenceNo: 1,
		}},
	}
	postJSON(t, server.Client(), server.URL+"/api/cases", create, http.StatusCreated)

	reviewURL := server.URL + "/api/cases/" + caseID + "/review"
	before := getReview(t, server.Client(), reviewURL)
	if before.Revision != 1 || before.Status != domain.StatusDraft {
		t.Fatalf("初次验收材料状态异常: revision=%d status=%s", before.Revision, before.Status)
	}

	freeze := application.SimpleCommand{Meta: application.Meta{
		RequestID: "freeze-review-cache", ExpectedRevision: 1, ActorID: "engineer-1", Role: "engineer",
	}}
	postJSON(t, server.Client(), server.URL+"/api/cases/"+caseID+"/freeze-baseline", freeze, http.StatusOK)

	after := getReview(t, server.Client(), reviewURL)
	if after.Revision != 2 || after.Status != domain.StatusBaselineFrozen {
		t.Fatalf("成功提交修订后仍返回旧验收材料: revision=%d status=%s", after.Revision, after.Status)
	}
}
