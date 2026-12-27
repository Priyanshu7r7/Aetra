package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"
	"time"

	"exim-backend/internal/models"
	"exim-backend/internal/service/ledger"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"gorm.io/gorm"
)

type auditPackEventVM struct {
	SeqNo          int64
	OccurredStr    string
	RecordedStr    string
	EventClass     string
	Status         string
	Platform       string
	Direction      string
	Outcome        string
	ActorName      string
	ActorRole      string
	Summary        string
	Remarks        string
	BuyerResponse  string
	EvidenceName   string
	EvidenceSHA256 string
	IsImmutable    bool
	IsBackdated    bool
	IsRetracted    bool
	Diffs          []models.FieldDiff
	EventHashShort string
}

type auditPackTemplateData struct {
	PackUUID       string
	IsExternal     bool
	CompanyName    string
	CompanyAddress string
	DealName       string
	DealNumber     int
	BuyerOrg       string
	BuyerContact   string
	Corridor       string
	Incoterm       string
	PaymentMethod  string
	ExportedBy     string
	ExportedAtUTC  string
	ChainValid     bool
	ChainHeadSeq   int64
	ChainHeadHash  string
	IncludedCount  int
	RedactedCount  int
	Events         []auditPackEventVM
	Docs           []models.GeneratedDocument
	Notes          []models.DealNoteEntry
	Commitments    []models.DealCommitment
}

func randomPackUUID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "PK-" + strings.ToUpper(hex.EncodeToString(b))
}

const auditPackHTMLTemplate = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<style>
  @page { size: A4; margin: 14mm 12mm; }
  * { box-sizing: border-box; }
  body { font-family: 'Inter', -apple-system, BlinkMacSystemFont, sans-serif; color: #0f172a; font-size: 10.5px; line-height: 1.45; margin: 0; }
  .banner { padding: 8px 12px; border-radius: 6px; font-weight: 700; font-size: 10px; letter-spacing: 0.06em; text-transform: uppercase; margin-bottom: 12px; display: flex; justify-content: space-between; align-items: center; }
  .banner-ext { background: #ecfdf5; color: #065f46; border: 1px solid #a7f3d0; }
  .banner-int { background: #fef2f2; color: #991b1b; border: 1px solid #fecaca; }
  .header { border-bottom: 2px solid #0f172a; padding-bottom: 10px; margin-bottom: 12px; display: flex; justify-content: space-between; }
  .title { font-size: 17px; font-weight: 800; margin: 0 0 2px 0; }
  .sub { font-size: 10px; color: #475569; }
  .meta-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 6px; padding: 8px 10px; margin-bottom: 14px; }
  .meta-label { font-size: 8.5px; text-transform: uppercase; color: #64748b; font-weight: 700; }
  .meta-val { font-size: 10.5px; font-weight: 600; color: #0f172a; }
  .section-h { font-size: 11px; font-weight: 800; text-transform: uppercase; letter-spacing: 0.05em; color: #1e293b; border-bottom: 1px solid #cbd5e1; padding-bottom: 4px; margin: 14px 0 8px 0; }
  .event-row { border: 1px solid #e2e8f0; border-radius: 6px; padding: 8px 10px; margin-bottom: 7px; page-break-inside: avoid; }
  .event-row.immut { border-left: 3px solid #2563eb; background: #f8fafc; }
  .event-row.retracted { opacity: 0.65; background: #fff1f2; border-left: 3px solid #dc2626; }
  .event-top { display: flex; justify-content: space-between; gap: 8px; font-size: 9.5px; color: #475569; margin-bottom: 4px; }
  .badge { display: inline-block; padding: 1px 6px; border-radius: 4px; font-size: 8.5px; font-weight: 700; text-transform: uppercase; background: #e2e8f0; color: #1e293b; margin-right: 4px; }
  .badge-lock { background: #dbeafe; color: #1e40af; }
  .badge-warn { background: #fef3c7; color: #92400e; }
  .badge-ret { background: #fee2e2; color: #991b1b; }
  .summary { font-size: 10.5px; font-weight: 600; color: #0f172a; margin-bottom: 3px; }
  .diff-list { margin-top: 4px; padding-left: 8px; border-left: 2px solid #cbd5e1; font-size: 9.5px; }
  .note-card { border: 1px solid #fde68a; background: #fffbeb; border-radius: 6px; padding: 7px 10px; margin-bottom: 6px; page-break-inside: avoid; }
  table { width: 100%; border-collapse: collapse; font-size: 9.5px; margin-bottom: 10px; }
  th, td { border: 1px solid #e2e8f0; padding: 5px 7px; text-align: left; }
  th { background: #f1f5f9; font-weight: 700; text-transform: uppercase; font-size: 8.5px; color: #475569; }
  .mono { font-family: monospace; font-size: 8.5px; color: #475569; }
  .footer-box { margin-top: 16px; border-top: 1px solid #cbd5e1; padding-top: 8px; font-size: 8.5px; color: #475569; }
</style>
</head>
<body>
  <div class="banner {{if .IsExternal}}banner-ext{{else}}banner-int{{end}}">
    <span>{{if .IsExternal}}EXTERNAL / ARBITRATION AUDIT PACK — INTERNAL NOTES &amp; COSTING REDACTED{{else}}INTERNAL CONFIDENTIAL COMPLIANCE PACK — FULL RECORD{{end}}</span>
    <span>{{.PackUUID}}</span>
  </div>

  <div class="header">
    <div>
      <div class="title">DEAL LEDGER &amp; AUDIT RECORD</div>
      <div class="sub">{{.CompanyName}}{{if .CompanyAddress}} &middot; {{.CompanyAddress}}{{end}}</div>
    </div>
    <div style="text-align:right">
      <div class="sub"><strong>Chain Integrity:</strong> {{if .ChainValid}}VERIFIED ({{.IncludedCount}} events sealed){{else}}WARNING — CHAIN GAP{{end}}</div>
      <div class="sub"><strong>Head Hash:</strong> <span class="mono">{{.ChainHeadHash}}</span></div>
      <div class="sub"><strong>Generated:</strong> {{.ExportedAtUTC}} UTC by {{.ExportedBy}}</div>
    </div>
  </div>

  <div class="meta-grid">
    <div><div class="meta-label">Deal / Product</div><div class="meta-val">{{.DealName}} (Deal #{{.DealNumber}})</div></div>
    <div><div class="meta-label">Buyer / Counterparty</div><div class="meta-val">{{.BuyerOrg}} ({{.BuyerContact}})</div></div>
    <div><div class="meta-label">Corridor / Terms</div><div class="meta-val">{{.Corridor}} &middot; {{.Incoterm}} &middot; {{.PaymentMethod}}</div></div>
  </div>

  <div class="section-h">1. Cryptographically Chained Deal Timeline ({{len .Events}} entries{{if .IsExternal}}, {{.RedactedCount}} internal item(s) omitted{{end}})</div>
  {{if eq (len .Events) 0}}
    <p style="color:#64748b">No qualifying timeline events recorded for this mode.</p>
  {{else}}
    {{range .Events}}
    <div class="event-row {{if .IsImmutable}}immut{{end}} {{if .IsRetracted}}retracted{{end}}">
      <div class="event-top">
        <div>
          <span class="badge {{if .IsImmutable}}badge-lock{{end}}">#{{.SeqNo}} &middot; {{.EventClass}}</span>
          <span class="badge">{{.Platform}}</span>
          {{if .Direction}}<span class="badge">{{.Direction}}</span>{{end}}
          {{if .IsBackdated}}<span class="badge badge-warn">Backdated</span>{{end}}
          {{if .IsRetracted}}<span class="badge badge-ret">Retracted</span>{{end}}
        </div>
        <div>
          <strong>{{.ActorName}}</strong>{{if .ActorRole}} ({{.ActorRole}}){{end}} &middot; Occurred: {{.OccurredStr}}
        </div>
      </div>
      <div class="summary">{{.Summary}}</div>
      {{if .Remarks}}<div style="color:#334155;font-size:9.5px">Notes: {{.Remarks}}</div>{{end}}
      {{if .BuyerResponse}}<div style="color:#0369a1;font-size:9.5px">Counterparty Response: {{.BuyerResponse}}</div>{{end}}
      {{if .Diffs}}
        <div class="diff-list">
          {{range .Diffs}}<div><strong>{{.Label}}:</strong> <span>{{if .Old}}{{.Old}}{{else}}(empty){{end}}</span> &rarr; <span>{{if .New}}{{.New}}{{else}}(empty){{end}}</span></div>{{end}}
        </div>
      {{end}}
      {{if .EvidenceName}}
        <div class="mono" style="margin-top:3px">Evidence: {{.EvidenceName}} (SHA-256: {{.EvidenceSHA256}})</div>
      {{end}}
      <div class="mono" style="margin-top:2px">Recorded UTC: {{.RecordedStr}} &middot; Seal: {{.EventHashShort}}</div>
    </div>
    {{end}}
  {{end}}

  {{if .Docs}}
  <div class="section-h">2. Document Chain of Custody ({{len .Docs}} active documents)</div>
  <table>
    <thead><tr><th>Document</th><th>Number</th><th>Status</th><th>Version</th><th>SHA-256 Digest</th></tr></thead>
    <tbody>
      {{range .Docs}}
      <tr><td>{{.DocType}}</td><td>{{.DocNumber}}</td><td>{{.Status}}</td><td>v{{.Version}}</td><td class="mono">{{.PdfSha256}}</td></tr>
      {{end}}
    </tbody>
  </table>
  {{end}}

  {{if not .IsExternal}}
    {{if .Commitments}}
    <div class="section-h">3. Trade Commitments &amp; Follow-Ups ({{len .Commitments}})</div>
    <table>
      <thead><tr><th>Commitment</th><th>Owner</th><th>Due Date (UTC)</th><th>Status</th></tr></thead>
      <tbody>
        {{range .Commitments}}
        <tr><td>{{.Title}}</td><td>{{.AssignedToName}}</td><td>{{.DueAt.Format "02 Jan 2006"}}</td><td>{{.Status}}</td></tr>
        {{end}}
      </tbody>
    </table>
    {{end}}

    {{if .Notes}}
    <div class="section-h">4. Internal Team Notes ({{len .Notes}}) — Confidential</div>
    {{range .Notes}}
    <div class="note-card">
      <div style="font-size:9px;color:#92400e;font-weight:700">[{{.Category}}]{{if .IsPinned}} [PINNED]{{end}} &middot; {{.AuthorName}} &middot; {{.CreatedAt.Format "02 Jan 2006 15:04 UTC"}}</div>
      <div style="margin-top:3px">{{.Body}}</div>
    </div>
    {{end}}
    {{end}}
  {{end}}

  <div class="footer-box">
    Verification ID: <strong>{{.PackUUID}}</strong> &middot; Verify authenticity at <code>/api/public/verify/pack/{{.PackUUID}}</code> &middot; Head Seq #{{.ChainHeadSeq}}.
  </div>
</body>
</html>`

// BuildAuditPackHTML constructs the tamper-evident External or Internal HTML payload and returns
// its metadata preview (useful for both Chrome PDF rendering and privacy-leakage tests).
func BuildAuditPackHTML(db *gorm.DB, productID, firmID uint, mode string, actor ledger.ActorContext) (string, string, *models.DealAuditPack, error) {
	product, lead, err := ledger.VerifyDealOwnership(db, productID, firmID, actor.Role, true)
	if err != nil {
		return "", "", nil, err
	}

	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "internal" {
		mode = "external"
	}
	isExternal := mode == "external"

	var firm models.FirmProfile
	_ = db.First(&firm, lead.FirmID).Error

	var rawEvents []models.DealActivity
	if err := db.Where("product_id = ?", productID).Order("seq_no ASC").Find(&rawEvents).Error; err != nil {
		return "", "", nil, err
	}
	chainReport := ledger.VerifyChain(rawEvents)

	var docs []models.GeneratedDocument
	_ = db.Where("product_id = ? AND status NOT IN ?", productID, []string{"superseded", "void"}).Order("doc_type ASC, version DESC").Find(&docs).Error

	var notes []models.DealNoteEntry
	var commitments []models.DealCommitment
	redactedCount := 0

	_ = db.Where("product_id = ?", productID).Order("is_pinned DESC, created_at DESC").Find(&notes).Error
	_ = db.Where("product_id = ?", productID).Order("due_at ASC").Find(&commitments).Error

	vms := make([]auditPackEventVM, 0, len(rawEvents))
	for i := range rawEvents {
		ev := &rawEvents[i]
		// Strict external privacy filter: omit internal compliance/red-flag-only entries & internal notes.
		if isExternal && (ev.EventClass == models.EventClassComplianceAudit || ev.Visibility == models.VisibilityTeamInternal) {
			redactedCount++
			continue
		}

		var diffs []models.FieldDiff
		if ev.DiffJSON != "" {
			_ = json.Unmarshal([]byte(ev.DiffJSON), &diffs)
		}

		occStr := ev.CreatedAt.UTC().Format("02 Jan 2006 15:04 UTC")
		if ev.OccurredAt != nil {
			occStr = ev.OccurredAt.UTC().Format("02 Jan 2006 15:04 UTC")
		}
		recStr := occStr
		if !ev.RecordedAt.IsZero() {
			recStr = ev.RecordedAt.UTC().Format("02 Jan 2006 15:04 UTC")
		}
		shortHash := ev.EventHash
		if len(shortHash) > 16 {
			shortHash = shortHash[:16] + "..."
		}

		vms = append(vms, auditPackEventVM{
			SeqNo:          ev.SeqNo,
			OccurredStr:    occStr,
			RecordedStr:    recStr,
			EventClass:     ev.EventClass,
			Status:         ev.Status,
			Platform:       ev.Platform,
			Direction:      ev.Direction,
			Outcome:        ev.Outcome,
			ActorName:      ev.ActorName,
			ActorRole:      ev.ActorRole,
			Summary:        ev.Summary,
			Remarks:        ev.Remarks,
			BuyerResponse:  ev.BuyerResponse,
			EvidenceName:   ev.EvidenceFileName,
			EvidenceSHA256: ev.EvidenceSHA256,
			IsImmutable:    models.IsImmutableClass(ev.EventClass),
			IsBackdated:    ev.IsBackdated,
			IsRetracted:    ev.Status == models.LedgerStatusRetracted,
			Diffs:          diffs,
			EventHashShort: shortHash,
		})
	}

	if isExternal {
		redactedCount += len(notes)
		notes = nil
		commitments = nil
	}

	packUUID := randomPackUUID()
	nowUTC := time.Now().UTC()
	shortHead := chainReport.HeadHash
	if len(shortHead) > 20 {
		shortHead = shortHead[:20] + "..."
	}

	tplData := auditPackTemplateData{
		PackUUID:       packUUID,
		IsExternal:     isExternal,
		CompanyName:    firm.CompanyName,
		CompanyAddress: firm.CompanyAddress,
		DealName:       product.ProductName,
		DealNumber:     product.DealNumber,
		BuyerOrg:       lead.OrganizationName,
		BuyerContact:   lead.ContactName,
		Corridor:       fmt.Sprintf("%s -> %s", product.OriginCountry, product.DestinationCountry),
		Incoterm:       product.Incoterm,
		PaymentMethod:  product.PaymentMethod,
		ExportedBy:     actor.Name,
		ExportedAtUTC:  nowUTC.Format("02 Jan 2006 15:04"),
		ChainValid:     chainReport.Valid,
		ChainHeadSeq:   chainReport.HeadSeq,
		ChainHeadHash:  shortHead,
		IncludedCount:  len(vms),
		RedactedCount:  redactedCount,
		Events:         vms,
		Docs:           docs,
		Notes:          notes,
		Commitments:    commitments,
	}

	tmpl, err := template.New("audit_pack").Parse(auditPackHTMLTemplate)
	if err != nil {
		return "", "", nil, err
	}
	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, tplData); err != nil {
		return "", "", nil, err
	}

	packMeta := &models.DealAuditPack{
		PackUUID:         packUUID,
		ProductID:        productID,
		FirmID:           lead.FirmID,
		Mode:             mode,
		ExportedByUserID: actor.UserID,
		ExportedByName:   actor.Name,
		ChainHeadSeq:     chainReport.HeadSeq,
		ChainHeadHash:    chainReport.HeadHash,
		IncludedCount:    len(vms),
		RedactedCount:    redactedCount,
		CreatedAt:        nowUTC,
	}

	safeName := strings.ReplaceAll(strings.TrimSpace(product.ProductName), " ", "_")
	if safeName == "" {
		safeName = fmt.Sprintf("Deal_%d", productID)
	}
	fileName := fmt.Sprintf("Revoxim_%sAuditPack_%s_%s.pdf",
		strings.ToUpper(mode[:1])+mode[1:], safeName, nowUTC.Format("2006-01-02"))

	return htmlBuf.String(), fileName, packMeta, nil
}

// GenerateAuditPackPDF compiles a tamper-evident External or Internal Audit Pack PDF via headless Chrome
// and records its canonical SHA-256 digest in deal_audit_packs.
func GenerateAuditPackPDF(db *gorm.DB, productID, firmID uint, mode string, actor ledger.ActorContext) ([]byte, string, *models.DealAuditPack, error) {
	htmlStr, fileName, packRec, err := BuildAuditPackHTML(db, productID, firmID, mode, actor)
	if err != nil {
		return nil, "", nil, err
	}

	pdfBytes, err := renderHTMLToPDFBytes(htmlStr)
	if err != nil {
		return nil, "", nil, err
	}

	packRec.PDFSHA256 = ComputeSHA256(pdfBytes)
	_ = db.Create(packRec).Error

	return pdfBytes, fileName, packRec, nil
}

func renderHTMLToPDFBytes(htmlContent string) ([]byte, error) {
	ctx, cancel := createChromeContext()
	defer cancel()

	var pdfBuf []byte
	ctxTimeout, cancelTimeout := context.WithTimeout(ctx, 25*time.Second)
	defer cancelTimeout()

	err := chromedp.Run(ctxTimeout,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(c context.Context) error {
			frameTree, err := page.GetFrameTree().Do(c)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(c)
		}),
		chromedp.ActionFunc(func(c context.Context) error {
			var err error
			pdfBuf, _, err = page.PrintToPDF().
				WithPrintBackground(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0.4).
				WithMarginBottom(0.4).
				WithMarginLeft(0.35).
				WithMarginRight(0.35).
				Do(c)
			return err
		}),
	)
	return pdfBuf, err
}
