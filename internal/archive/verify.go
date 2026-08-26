package archive

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"muralwitness/internal/domain"
)

func (b *Builder) Verify(body []byte, c *domain.Case, currentEventRoot, acceptedEventRoot string) (Verification, error) {
	result := Verification{ArchiveDigest: b.archiveDigest(body), Checks: []VerificationCheck{}, MismatchReasons: []string{}}
	add := func(name string, valid bool, message, expected, actual string) {
		result.Checks = append(result.Checks, VerificationCheck{Name: name, Valid: valid, Message: message, Expected: expected, Actual: actual})
		if !valid {
			result.MismatchReasons = append(result.MismatchReasons, message)
		}
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	var pkg Package
	if err := d.Decode(&pkg); err != nil {
		add("archive_json", false, "归档 JSON 无法解析: "+err.Error(), "有效归档对象", "解析失败")
		return result, nil
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		add("archive_json", false, "归档包含额外 JSON 内容", "单一归档对象", "存在额外内容")
		return result, nil
	}
	add("archive_json", true, "归档 JSON 结构有效", "", "")
	result.CaseID = pkg.Certificate.CaseID
	result.Revision = pkg.Certificate.AcceptedRevision
	result.EventRootDigest = pkg.Certificate.EventRootDigest
	result.EvidenceRootDigest = pkg.Certificate.EvidenceRootDigest
	add("format_version", pkg.Certificate.FormatVersion == FormatVersion, "归档格式版本不匹配", FormatVersion, pkg.Certificate.FormatVersion)
	if c == nil {
		add("case_identity", false, "缺少用于校验的案件快照", pkg.Certificate.CaseID, "")
		return result, nil
	}
	result.FinalStatus = c.Status
	add("case_identity", pkg.Certificate.CaseID == c.CaseID, "归档案件标识不一致", c.CaseID, pkg.Certificate.CaseID)
	add("final_status", c.Status == domain.StatusArchived, "案件最终状态不是 archived", string(domain.StatusArchived), string(c.Status))
	add("archive_digest", result.ArchiveDigest == c.ArchiveDigest, "归档文件摘要与案件记录不一致", c.ArchiveDigest, result.ArchiveDigest)
	add("terminal_revision", pkg.Certificate.AcceptedRevision+1 == c.Revision, "归档接受修订与终局修订不一致", fmt.Sprintf("%d", c.Revision-1), fmt.Sprintf("%d", pkg.Certificate.AcceptedRevision))
	certificateFactsValid := pkg.Certificate.CertificateID == "CERT-"+c.CaseID && pkg.Certificate.CaveName == c.CaveName && pkg.Certificate.MuralName == c.MuralName && pkg.Certificate.ZoneCount == len(c.Zones) && pkg.Certificate.BatchCount == len(c.Batches) && pkg.Certificate.DeviationCount == len(c.Deviations) && pkg.Certificate.ObservationCount == len(c.Windows) && pkg.Certificate.Conclusion == "治理验收通过"
	add("certificate", certificateFactsValid, "证书事实与案件快照不一致", "案件终局事实", "证书字段")

	packageEventRoot, eventErr := eventChainRoot(pkg.EventFrames)
	packageEventsValid := eventErr == nil && int64(len(pkg.EventFrames)) == pkg.Certificate.AcceptedRevision && packageEventRoot == pkg.Certificate.EventRootDigest
	add("archive_event_chain", packageEventsValid, "归档内事件摘要链不一致", pkg.Certificate.EventRootDigest, packageEventRoot)
	add("accepted_event_root", acceptedEventRoot != "" && acceptedEventRoot == pkg.Certificate.EventRootDigest, "证书事件根与案件接受修订不一致", acceptedEventRoot, pkg.Certificate.EventRootDigest)
	add("terminal_event_root", currentEventRoot != "" && currentEventRoot != acceptedEventRoot, "终局事件根未包含独立封存事件", "不同于接受事件根", currentEventRoot)

	expectedBaseline, _ := canonical(frozenBaseline(c))
	add("baseline_evidence", sum(pkg.Baseline) == sum(expectedBaseline), "冻结基线内容摘要不一致", sum(expectedBaseline), sum(pkg.Baseline))
	expectedPlan, _ := canonical(frozenPlan(c))
	add("plan_evidence", sum(pkg.Plan) == sum(expectedPlan), "冻结方案内容摘要不一致", sum(expectedPlan), sum(pkg.Plan))
	add("batch_facts", domain.Digest(pkg.Batches) == domain.Digest(c.Batches), "归档批次事实与案件不一致", domain.Digest(c.Batches), domain.Digest(pkg.Batches))
	add("deviation_facts", domain.Digest(pkg.Deviations) == domain.Digest(c.Deviations), "归档偏差事实与案件不一致", domain.Digest(c.Deviations), domain.Digest(pkg.Deviations))
	add("observation_facts", domain.Digest(pkg.Observations) == domain.Digest(c.Windows), "归档观察事实与案件不一致", domain.Digest(c.Windows), domain.Digest(pkg.Observations))
	decisionValid := len(c.Decisions) > 0 && domain.Digest(pkg.Acceptance) == domain.Digest(c.Decisions[len(c.Decisions)-1])
	add("acceptance_fact", decisionValid, "归档验收事实与案件不一致", "最终接受决定", "归档接受决定")

	expectedEvidence := []EvidenceItem{{Kind: "baseline", ID: "frozen-baseline", Digest: sum(pkg.Baseline)}, {Kind: "plan", ID: "frozen-plan", Digest: sum(pkg.Plan)}}
	for _, batch := range pkg.Batches {
		if domain.ValidDigest(batch.EvidenceDigest) {
			expectedEvidence = append(expectedEvidence, EvidenceItem{Kind: "batch_evidence", ID: batch.BatchID, Digest: batch.EvidenceDigest})
		}
	}
	for _, window := range pkg.Observations {
		raw, _ := canonical(window)
		expectedEvidence = append(expectedEvidence, EvidenceItem{Kind: "observation", ID: window.WindowID, Digest: sum(raw)})
	}
	manifestRoot := evidenceRoot(pkg.Evidence)
	expectedManifestRoot := evidenceRoot(expectedEvidence)
	add("evidence_manifest_items", manifestRoot == expectedManifestRoot, "证据清单项目与归档事实不一致", expectedManifestRoot, manifestRoot)
	add("evidence_root", manifestRoot == pkg.Certificate.EvidenceRootDigest, "证据根摘要与证书不一致", pkg.Certificate.EvidenceRootDigest, manifestRoot)
	result.Valid = len(result.MismatchReasons) == 0
	return result, nil
}
