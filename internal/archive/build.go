package archive

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"muralwitness/internal/domain"
)

type Builder struct {
	digestCache map[string]string
}

const archiveDigestCacheLimit = 64

func NewBuilder() *Builder {
	return &Builder{digestCache: map[string]string{}}
}

func (b *Builder) archiveDigest(body []byte) string {
	key := string(body)
	if digest, ok := b.digestCache[key]; ok {
		return digest
	}
	digest := sum(body)
	if len(b.digestCache) >= archiveDigestCacheLimit {
		for cachedBody := range b.digestCache {
			delete(b.digestCache, cachedBody)
			break
		}
	}
	b.digestCache[key] = digest
	return digest
}
func canonical(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(b.Bytes()), nil
}
func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func evidenceRoot(items []EvidenceItem) string {
	cp := append([]EvidenceItem(nil), items...)
	sort.Slice(cp, func(i, j int) bool {
		if cp[i].Kind == cp[j].Kind {
			return cp[i].ID < cp[j].ID
		}
		return cp[i].Kind < cp[j].Kind
	})
	b, _ := canonical(cp)
	return sum(b)
}
func eventChainRoot(frames []EventFrame) (string, error) {
	previous := ""
	for index, frame := range frames {
		if frame.Revision != int64(index+1) || frame.PreviousDigest != previous {
			return "", errors.New("事件修订不连续")
		}
		h := sha256.New()
		h.Write([]byte(previous))
		h.Write(frame.Payload)
		previous = hex.EncodeToString(h.Sum(nil))
		if previous != frame.Digest {
			return "", errors.New("事件帧摘要不一致")
		}
	}
	return previous, nil
}

type baselineZone struct {
	ZoneID          string  `json:"zone_id"`
	Label           string  `json:"label"`
	MaterialClass   string  `json:"material_class"`
	AffectedAreaCM2 float64 `json:"affected_area_cm2"`
	GrowthActivity  string  `json:"growth_activity"`
	ImageDigest     string  `json:"image_digest"`
	SequenceNo      int     `json:"sequence_no"`
}

func frozenBaseline(c *domain.Case) any {
	zones := make([]baselineZone, 0, len(c.Zones))
	for _, zone := range c.Zones {
		zones = append(zones, baselineZone{ZoneID: zone.ZoneID, Label: zone.Label, MaterialClass: zone.MaterialClass, AffectedAreaCM2: zone.AffectedAreaCM2, GrowthActivity: zone.GrowthActivity, ImageDigest: zone.ImageDigest, SequenceNo: zone.SequenceNo})
	}
	return struct {
		Environment domain.InitialEnvironment `json:"environment"`
		Zones       []baselineZone            `json:"zones"`
		Summary     *domain.BaselineSummary   `json:"summary"`
	}{c.Environment, zones, c.BaselineSummary}
}

func frozenPlan(c *domain.Case) any {
	return struct {
		Plan        *domain.Plan        `json:"plan"`
		RiskSummary *domain.RiskSummary `json:"risk_summary"`
		PlanSummary *domain.PlanSummary `json:"plan_summary"`
	}{c.Plan, c.RiskSummary, c.PlanSummary}
}

func (b *Builder) Build(c *domain.Case, eventRoot string, eventFrames []EventFrame) ([]byte, string, error) {
	if c == nil || c.Status != domain.StatusAccepted {
		return nil, "", errors.New("只有已验收案件可以生成归档")
	}
	if c.OpenDeviation() != nil {
		return nil, "", errors.New("存在未解决偏差，不能生成归档")
	}
	if c.BaselineFrozenAt == nil || c.PlanFrozenAt == nil || c.AcceptedAt == nil || c.Plan == nil {
		return nil, "", errors.New("终局事实不完整")
	}
	if len(c.Decisions) == 0 || c.Decisions[len(c.Decisions)-1].Decision != "accept" {
		return nil, "", errors.New("缺少接受决定")
	}
	if !c.ObservationsComplete() {
		return nil, "", errors.New("最新观察窗口未全部通过")
	}
	computedEventRoot, err := eventChainRoot(eventFrames)
	if err != nil || int64(len(eventFrames)) != c.Revision || computedEventRoot != eventRoot {
		return nil, "", fmt.Errorf("事件根摘要与案件修订不一致: expected=%s actual=%s", eventRoot, computedEventRoot)
	}
	baseline, err := canonical(frozenBaseline(c))
	if err != nil {
		return nil, "", err
	}
	plan, err := canonical(frozenPlan(c))
	if err != nil {
		return nil, "", err
	}
	items := []EvidenceItem{{Kind: "baseline", ID: "frozen-baseline", Digest: sum(baseline)}, {Kind: "plan", ID: "frozen-plan", Digest: sum(plan)}}
	for _, x := range c.Batches {
		if domain.ValidDigest(x.EvidenceDigest) {
			items = append(items, EvidenceItem{Kind: "batch_evidence", ID: x.BatchID, Digest: x.EvidenceDigest})
		}
	}
	for _, x := range c.Windows {
		raw, _ := canonical(x)
		items = append(items, EvidenceItem{Kind: "observation", ID: x.WindowID, Digest: sum(raw)})
	}
	root := evidenceRoot(items)
	decision := c.Decisions[len(c.Decisions)-1]
	cert := Certificate{FormatVersion: FormatVersion, CertificateID: "CERT-" + c.CaseID, CaseID: c.CaseID, CaveName: c.CaveName, MuralName: c.MuralName, AcceptedRevision: c.Revision, BaselineFrozenAt: c.BaselineFrozenAt.UTC(), PlanFrozenAt: c.PlanFrozenAt.UTC(), AcceptedAt: c.AcceptedAt.UTC(), ZoneCount: len(c.Zones), BatchCount: len(c.Batches), DeviationCount: len(c.Deviations), ObservationCount: len(c.Windows), ReviewerID: decision.ReviewerID, Conclusion: "治理验收通过", EventRootDigest: eventRoot, EvidenceRootDigest: root}
	pkg := Package{Certificate: cert, Baseline: baseline, Plan: plan, Batches: append([]domain.TreatmentBatch{}, c.Batches...), Deviations: append([]domain.Deviation{}, c.Deviations...), Observations: append([]domain.ObservationWindow{}, c.Windows...), Acceptance: decision, Evidence: items, EventFrames: append([]EventFrame{}, eventFrames...)}
	body, err := canonical(pkg)
	if err != nil {
		return nil, "", err
	}
	return body, b.archiveDigest(body), nil
}
