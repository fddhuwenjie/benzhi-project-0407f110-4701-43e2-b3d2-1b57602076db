package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"muralwitness/internal/application"
	"muralwitness/internal/domain"
)

type smokeClient struct {
	base     string
	client   *http.Client
	revision int64
	caseID   string
	seq      int
}

func (c *smokeClient) meta(actor string) application.Meta {
	c.seq++
	roles := map[string]string{"engineer-create": "engineer", "engineer-baseline": "engineer", "engineer-risk": "engineer", "approver-01": "approver", "operator-lead": "operator", "operator-01": "operator", "monitor-01": "monitor", "reviewer-independent": "reviewer", "archivist-01": "archivist", "auditor-01": "reviewer"}
	return application.Meta{RequestID: fmt.Sprintf("selfcheck-%03d", c.seq), ExpectedRevision: c.revision, ActorID: actor, Role: roles[actor]}
}
func (c *smokeClient) call(method, path string, body any) (map[string]any, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s %s 返回 %d: %s", method, path, resp.StatusCode, string(raw))
	}
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var out map[string]any
	if err = json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if cv, ok := out["case"].(map[string]any); ok {
		if rev, ok := cv["revision"].(float64); ok {
			c.revision = int64(rev)
		}
	}
	return out, nil
}
func (c *smokeClient) post(action string, v any) error {
	_, err := c.call(http.MethodPost, "/api/cases/"+c.caseID+"/"+action, v)
	return err
}
func runSelfcheck(addr string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "mural-witness-selfcheck-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	handler, err := assemble(dir)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	server := newHTTPServer(addr, handler)
	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(listener) }()
	defer func() {
		shutdownCtx, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		_ = server.Shutdown(shutdownCtx)
		<-serveDone
	}()
	client := &smokeClient{base: "http://" + listener.Addr().String(), client: &http.Client{Timeout: 5 * time.Second}, caseID: "selfcheck-case"}
	if err = performFlow(ctx, client); err != nil {
		return err
	}
	fmt.Println("自检通过：完整接受、封存、下载和摘要校验流程成功")
	return nil
}
func performFlow(ctx context.Context, c *smokeClient) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	now := time.Now().UTC()
	hashes := []string{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc", "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}
	create := application.CreateCommand{Meta: c.meta("engineer-create"), CaseID: c.caseID, CaveName: "自检洞窟", MuralName: "自检壁画", Environment: domain.InitialEnvironment{TemperatureC: 20, HumidityPercent: 50}, Zones: []domain.MuralZone{{ZoneID: "zone-1", Label: "上区", MaterialClass: "矿物颜料层", AffectedAreaCM2: 4, GrowthActivity: "active", ImageDigest: hashes[0], SequenceNo: 1}, {ZoneID: "zone-2", Label: "下区", MaterialClass: "灰泥层", AffectedAreaCM2: 3, GrowthActivity: "active", ImageDigest: hashes[1], SequenceNo: 2}}}
	out, err := c.call(http.MethodPost, "/api/cases", create)
	if err != nil {
		return err
	}
	if cv, ok := out["case"].(map[string]any); ok {
		c.revision = int64(cv["revision"].(float64))
	}
	if err = c.post("freeze-baseline", application.SimpleCommand{Meta: c.meta("engineer-baseline")}); err != nil {
		return err
	}
	if err = c.post("assess-risks", application.RiskCommand{Meta: c.meta("engineer-risk"), Risks: map[string]string{"zone-1": "high", "zone-2": "medium"}}); err != nil {
		return err
	}
	plan := domain.Plan{TestZoneID: "zone-1", MethodCode: "BIO-CLEAN-01", MaxDose: 10, MinTemperatureC: 10, MaxTemperatureC: 30, MinHumidityPercent: 30, MaxHumidityPercent: 70, MaxRecurrenceAreaCM2: 1, RequiredWindows: 2, ChemicalRestrictions: []string{"禁止含氯药剂"}, StopConditions: []string{"环境越限即停工"}, ApproverID: "approver-01"}
	if err = c.post("freeze-plan", application.PlanCommand{Meta: c.meta("approver-01"), Plan: plan}); err != nil {
		return err
	}
	if err = c.post("start-treatment", application.SimpleCommand{Meta: c.meta("operator-lead")}); err != nil {
		return err
	}
	for i, zone := range []string{"zone-1", "zone-2"} {
		batch := domain.TreatmentBatch{BatchID: fmt.Sprintf("batch-%d", i+1), ZoneID: zone, MethodCode: "BIO-CLEAN-01", StartedAt: now.Add(time.Duration(-20+i*5) * time.Minute), EndedAt: now.Add(time.Duration(-15+i*5) * time.Minute), DoseValue: 5, DoseUnit: "mL", TemperatureC: 20, HumidityPercent: 50, OperatorID: "operator-01", EvidenceDigest: hashes[i+2]}
		if err = c.post("record-batch", application.BatchCommand{Meta: c.meta("operator-01"), Batch: batch}); err != nil {
			return err
		}
	}
	for i := 1; i <= 2; i++ {
		w := domain.ObservationWindow{WindowID: fmt.Sprintf("window-%d", i), Ordinal: i, DueAt: now.Add(time.Duration(i) * 24 * time.Hour), ObservedAt: now.Add(time.Duration(-i) * time.Minute), RecurrenceAreaCM2: 0, ActivityResult: "negative", TemperatureC: 20, HumidityPercent: 50}
		if err = c.post("record-observation", application.ObservationCommand{Meta: c.meta("monitor-01"), Window: w}); err != nil {
			return err
		}
	}
	decision := domain.AcceptanceDecision{DecisionID: "decision-1", Decision: "accept", Comment: "独立复核通过", GapCodes: []string{}}
	if err = c.post("acceptance", application.AcceptanceCommand{Meta: c.meta("reviewer-independent"), Decision: decision}); err != nil {
		return err
	}
	if err = c.post("seal", application.SealCommand{Meta: c.meta("archivist-01")}); err != nil {
		return err
	}
	verification, err := c.call(http.MethodPost, "/api/cases/"+c.caseID+"/verify-archive", application.SimpleCommand{Meta: c.meta("auditor-01")})
	if err != nil {
		return err
	}
	if valid, ok := verification["valid"].(bool); !ok || !valid {
		return errors.New("归档逐项校验未通过")
	}
	resp, err := c.client.Get(c.base + "/api/cases/" + c.caseID + "/archive")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 || len(raw) < 100 {
		return errors.New("归档下载自检失败")
	}
	return nil
}
