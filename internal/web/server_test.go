package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"muralwitness/internal/application"
	"muralwitness/internal/archive"
	"muralwitness/internal/persistence"
)

func testHandler(t *testing.T) http.Handler {
	t.Helper()
	store, err := persistence.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return New(application.New(store, archive.NewBuilder(), application.RealClock{})).Handler()
}
func TestIndexAndSecurityHeaders(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	testHandler(t).ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("状态码 %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "壁画微生物侵染治理见证台") {
		t.Fatal("缺少工作台 HTML")
	}
	if w.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("缺少 CSP")
	}
}
func TestRejectCrossOriginWrite(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/cases", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://attacker.invalid")
	w := httptest.NewRecorder()
	testHandler(t).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("应拒绝跨源写入，实际 %d", w.Code)
	}
}

func TestDuplicateBaselineDigestLeavesNoCase(t *testing.T) {
	handler := testHandler(t)
	body := `{"meta":{"request_id":"request-duplicate","expected_revision":0,"actor_id":"engineer-01","role":"engineer"},"case_id":"case-duplicate","cave_name":"测试洞窟","mural_name":"测试壁画","environment":{"temperature_c":20,"humidity_percent":50},"zones":[{"zone_id":"zone-1","label":"一区","material_class":"颜料层","affected_area_cm2":2,"growth_activity":"active","image_digest":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","risk_level":"","sequence_no":1,"treatment_status":""},{"zone_id":"zone-2","label":"二区","material_class":"地仗层","affected_area_cm2":1,"growth_activity":"active","image_digest":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","risk_level":"","sequence_no":2,"treatment_status":""}]}`
	request := httptest.NewRequest(http.MethodPost, "/api/cases", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "duplicate_image_digest") {
		t.Fatalf("应返回重复摘要字段错误，实际 %d %s", response.Code, response.Body.String())
	}
	listRequest := httptest.NewRequest(http.MethodGet, "/api/cases", nil)
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, listRequest)
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"cases":[]`) {
		t.Fatalf("拒绝创建后不应保留半成品案件: %s", listResponse.Body.String())
	}
}
