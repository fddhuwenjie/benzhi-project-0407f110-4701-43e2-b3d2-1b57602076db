package command_error_chain_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"muralwitness/internal/application"
	"muralwitness/internal/archive"
	"muralwitness/internal/domain"
	"muralwitness/internal/persistence"
	"muralwitness/internal/web"
)

func TestCommandFacadePreservesDomainErrorTypes(t *testing.T) {
	store, err := persistence.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := application.New(store, archive.NewBuilder(), application.RealClock{})
	_, err = app.Create(application.CreateCommand{
		Meta:        application.Meta{RequestID: "create-error-chain", ActorID: "engineer-01", Role: "engineer"},
		CaseID:      "case-error-chain",
		CaveName:    "测试洞窟",
		MuralName:   "测试壁画",
		Environment: domain.InitialEnvironment{TemperatureC: 20, HumidityPercent: 50},
		Zones: []domain.MuralZone{{
			ZoneID: "zone-1", Label: "一区", MaterialClass: "颜料层", AffectedAreaCM2: 2,
			GrowthActivity: "active", ImageDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", SequenceNo: 1,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	handler := web.New(app).Handler()
	tests := []struct {
		name   string
		action string
		body   any
	}{
		{"start treatment", "start-treatment", application.SimpleCommand{Meta: meta("start-invalid", "operator-01", "operator")}},
		{"record batch", "record-batch", application.BatchCommand{Meta: meta("batch-invalid", "operator-01", "operator")}},
		{"record correction", "record-correction", application.CorrectionCommand{Meta: meta("correct-invalid", "engineer-01", "engineer")}},
		{"retest", "retest", application.RetestCommand{Meta: meta("retest-invalid", "monitor-01", "monitor")}},
		{"record observation", "record-observation", application.ObservationCommand{Meta: meta("observe-invalid", "monitor-01", "monitor")}},
		{"acceptance", "acceptance", application.AcceptanceCommand{Meta: meta("accept-invalid", "reviewer-01", "reviewer")}},
	}

	var failures []string
	for _, tc := range tests {
		body, marshalErr := json.Marshal(tc.body)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/cases/case-error-chain/"+tc.action, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != http.StatusConflict || !bytes.Contains(response.Body.Bytes(), []byte(`"error":"invalid_gate"`)) {
			failures = append(failures, tc.name)
		}
	}
	if len(failures) > 0 {
		t.Fatalf("TestCommandFacadePreservesDomainErrorTypes: 领域错误链丢失的命令: %v", failures)
	}
}

func meta(requestID, actorID, role string) application.Meta {
	return application.Meta{RequestID: requestID, ExpectedRevision: 1, ActorID: actorID, Role: role}
}
