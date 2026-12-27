package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"image"
	"image/jpeg"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"exim-backend/internal/cargo"
	"exim-backend/internal/models"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"golang.org/x/image/draw"
)

func createChromeContext() (context.Context, context.CancelFunc) {
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.DisableGPU,
		chromedp.NoSandbox,
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-software-rasterizer", true),
		chromedp.Flag("run-all-compositor-stages-before-draw", true),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, cancelCtx := chromedp.NewContext(allocCtx)

	// Ensure the browser is started
	if err := chromedp.Run(ctx); err != nil {
		log.Printf("Failed to initialize headless Chrome: %v", err)
	}

	return ctx, func() {
		cancelCtx()
		cancelAlloc()
	}
}

// quotationTplData is the data model passed into the Go HTML template
type packingListTplData struct {
	DocNumber              string
	IsDraft                bool
	LogoDataURI            template.URL
	SignatureDataURI       template.URL
	StampDataURI           template.URL
	D                      map[string]string
	Containers             []map[string]interface{}
	LineItems              []map[string]interface{}
	ContinuationPages      []cargo.TraceabilityContinuationPage
	TraceabilityCols       ContinuationColumnLabels
	TraceabilityTotalItems int
}

type quotationTplData struct {
	DocNumber        string
	IsDraft          bool
	LogoDataURI      template.URL
	SignatureDataURI template.URL
	StampDataURI     template.URL
	D                map[string]string
	AdditionalClauses []AdditionalClause
}

type shippingInstructionsTplData struct {
	DocNumber        string
	IsDraft          bool
	LogoDataURI      template.URL
	SignatureDataURI template.URL
	StampDataURI     template.URL
	D                map[string]string
	Containers       []map[string]interface{}
	LineItems        []map[string]interface{}
}

type commercialInvoiceTplData struct {
	DocNumber              string
	IsDraft                bool
	LogoDataURI            template.URL
	SignatureDataURI       template.URL
	StampDataURI           template.URL
	D                      map[string]string
	IsSplitTT              bool
	FreightText            string
	InsuranceText          string
	StatutoryDecl          string
	ContinuationPages      []cargo.TraceabilityContinuationPage
	TraceabilityCols       ContinuationColumnLabels
	TraceabilityTotalItems int
}

// decodeContinuationScheduleFromRaw extracts strongly-typed continuation pages and column headers cleanly in one place.
func decodeContinuationScheduleFromRaw(data map[string]interface{}) ([]cargo.TraceabilityContinuationPage, ContinuationColumnLabels, int) {
	if data == nil {
		return nil, ContinuationColumnLabels{}, 0
	}
	var pages []cargo.TraceabilityContinuationPage
	if rawPages, ok := data["continuation_pages"]; ok && rawPages != nil {
		if b, err := json.Marshal(rawPages); err == nil {
			_ = json.Unmarshal(b, &pages)
		}
	}
	cols := ContinuationColumnLabelsForHS(strVal(data, "hs_code"))
	if rawCols, ok := data["traceability_cols"]; ok && rawCols != nil {
		if b, err := json.Marshal(rawCols); err == nil {
			_ = json.Unmarshal(b, &cols)
		}
	}
	totalItems := 0
	for _, p := range pages {
		totalItems += len(p.Rows)
	}
	return pages, cols, totalItems
}

type nonDgDeclarationTplData struct {
	DocNumber        string
	IsDraft          bool
	LogoDataURI      template.URL
	SignatureDataURI template.URL
	StampDataURI     template.URL
	D                map[string]string
}

type sliTplData struct {
	DocNumber        string
	IsDraft          bool
	LogoDataURI      template.URL
	SignatureDataURI template.URL
	StampDataURI     template.URL
	D                map[string]string
}

type cooTplData struct {
	DocNumber        string
	IsDraft          bool
	LogoDataURI      template.URL
	SignatureDataURI template.URL
	StampDataURI     template.URL
	D                map[string]string
	Containers       []map[string]interface{}
}

// AdditionalClause represents a custom clause injected from the deal workspace.
type AdditionalClause struct {
	Title   string
	Content template.HTML
}

func (t *quotationTplData) GetValue(key, fallback string) string {
	val := t.D[key]
	if strings.TrimSpace(val) == "" || val == "—" {
		return fallback
	}
	if key == "total_value" || key == "unit_price" {
		currency := t.D["currency"]
		if currency == "" {
			currency = "USD"
		}
		// Basic strip of currency from value if it exists at the end
		if strings.HasSuffix(strings.ToUpper(val), strings.ToUpper(currency)) {
			val = strings.TrimSpace(val[:len(val)-len(currency)])
		}
	}
	return val
}

func (t *quotationTplData) FormatNumber(key, fallback string) string {
	val := t.GetValue(key, fallback)
	if val == fallback {
		return val
	}
	parts := strings.Split(val, ".")
	intPart := parts[0]
	var decPart string
	if len(parts) > 1 {
		decPart = "." + parts[1]
	} else {
		decPart = ".00"
	}
	
	// Add commas
	var result []byte
	n := len(intPart)
	for i := 0; i < n; i++ {
		if i > 0 && (n-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, intPart[i])
	}
	return string(result) + decPart
}

func (t *quotationTplData) FormatQty(key, fallback string) string {
	val := t.GetValue(key, fallback)
	if val == fallback || val == "" {
		return fallback
	}
	parts := strings.Split(val, ".")
	intPart := parts[0]
	var decPart string
	if len(parts) > 1 && parts[1] != "" && parts[1] != "0" && parts[1] != "00" {
		decPart = "." + parts[1]
	}
	var result []byte
	n := len(intPart)
	for i := 0; i < n; i++ {
		if i > 0 && (n-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, intPart[i])
	}
	return string(result) + decPart
}

func (t *quotationTplData) SpecialConditions() []string {
	raw := t.GetValue("special_conditions", "")
	incoterm := t.GetValue("incoterm", "")
	pol := t.GetValue("port_of_loading", "")

	basis := "Price is basis agreed delivery term."
	if incoterm != "" && incoterm != "—" {
		basis = fmt.Sprintf("Price basis: %s %s.", incoterm, pol)
	}

	defaultConditions := []string{
		basis,
		"Payment terms strictly as stated in Commercial Terms.",
		"Quantity tolerance of ±5% at Seller's option as per international trade custom.",
		"Quotation subject to final written confirmation upon receipt of formal Purchase Order.",
	}

	if raw == "" || raw == "—" {
		return defaultConditions
	}

	lines := strings.Split(raw, "\n")
	var cleaned []string
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			cleaned = append(cleaned, l)
		}
	}
	if len(cleaned) > 1 {
		return cleaned
	}

	re := regexp.MustCompile(`(?:\s*(?:^|\b)\d+[\.\)]\s*)`)
	parts := re.Split(raw, -1)
	var result []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	if len(result) > 1 {
		return result
	}
	return []string{raw}
}

func (t *quotationTplData) GetHTML(key string) template.HTML {
	val := t.D[key]
	if strings.TrimSpace(val) == "" || val == "—" {
		return ""
	}
	return template.HTML(val)
}

func (t *quotationTplData) HasValue(key string) bool {
	val := t.D[key]
	return strings.TrimSpace(val) != "" && val != "—"
}

func (t *quotationTplData) FieldClass(key, fallback string) string {
	if t.IsDraft && t.GetValue(key, fallback) == "—" {
		return "field-empty"
	}
	return ""
}

// InsuranceText auto-detects insurance responsibility from the Incoterm per Incoterms® 2020 rules.
func (t *quotationTplData) InsuranceText() string {
	incoterm := strings.ToUpper(strings.TrimSpace(t.D["incoterm"]))
	if strings.HasPrefix(incoterm, "CIF") {
		return "Marine Insurance covered by Seller (110% CIF value, Institute Cargo Clauses C minimum)"
	}
	if strings.HasPrefix(incoterm, "CIP") {
		return "Covered by Seller (110% CIP value, Institute Cargo Clauses A)"
	}
	if strings.HasPrefix(incoterm, "DAP") || strings.HasPrefix(incoterm, "DPU") || strings.HasPrefix(incoterm, "DDP") {
		return "To be arranged by Seller"
	}
	if strings.HasPrefix(incoterm, "EXW") {
		return "" // No insurance line for EXW
	}
	// FOB, FCA, CFR, CPT — buyer arranges
	return "To be arranged by Buyer"
}

// IsLC detects if the payment method or terms indicate a Letter of Credit.
func (t *quotationTplData) IsLC() bool {
	method := strings.ToLower(t.GetValue("payment_method", ""))
	terms := strings.ToLower(t.GetValue("payment_terms", ""))
	return strings.Contains(method, "lc") || strings.Contains(method, "letter of credit") ||
		strings.Contains(terms, "lc") || strings.Contains(terms, "letter of credit")
}

// optimizeImageForDoc scales down large images (e.g., massive uncompressed stamps or logos)
// to standard print-ready resolution (maxDim px) and caches the result next to the original file.
func optimizeImageForDoc(path string, maxDim int) ([]byte, string) {
	mime := "image/png"
	lower := strings.ToLower(path)
	isJpeg := strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg")
	if isJpeg {
		mime = "image/jpeg"
	} else if strings.HasSuffix(lower, ".gif") {
		mime = "image/gif"
	} else if strings.HasSuffix(lower, ".svg") {
		mime = "image/svg+xml"
	} else if strings.HasSuffix(lower, ".webp") {
		mime = "image/webp"
	}

	// SVGs are vector, don't downscale
	if mime == "image/svg+xml" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, ""
		}
		return data, mime
	}

	origInfo, err := os.Stat(path)
	if err != nil {
		return nil, ""
	}

	// If file is already small (< 100 KB), no optimization needed
	if origInfo.Size() < 100*1024 {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, ""
		}
		return data, mime
	}

	// Check if cached optimized image exists and is fresh
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	cacheName := fmt.Sprintf(".opt_%d_%s", maxDim, base)
	if !isJpeg && !strings.HasSuffix(lower, ".png") {
		cacheName = fmt.Sprintf(".opt_%d_%s.png", maxDim, strings.TrimSuffix(base, ext))
	}
	cachePath := filepath.Join(dir, cacheName)

	if cInfo, cErr := os.Stat(cachePath); cErr == nil {
		if cInfo.ModTime().After(origInfo.ModTime()) || cInfo.ModTime().Equal(origInfo.ModTime()) {
			if cData, err := os.ReadFile(cachePath); err == nil && len(cData) > 0 {
				if isJpeg {
					return cData, "image/jpeg"
				}
				return cData, "image/png"
			}
		}
	}

	// Decode source image
	f, err := os.Open(path)
	if err != nil {
		return nil, ""
	}
	defer f.Close()

	src, format, err := image.Decode(f)
	if err != nil {
		// If decoding failed, fallback to reading raw bytes
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, ""
		}
		return data, mime
	}

	b := src.Bounds()
	w, h := b.Dx(), b.Dy()

	// If already within bounds, return original
	if w <= maxDim && h <= maxDim {
		data, readErr := os.ReadFile(path)
		if readErr == nil {
			return data, mime
		}
	}

	// Calculate new proportional dimensions
	var newW, newH int
	if w > h {
		newW = maxDim
		newH = (h * maxDim) / w
	} else {
		newH = maxDim
		newW = (w * maxDim) / h
	}
	if newW < 1 {
		newW = 1
	}
	if newH < 1 {
		newH = 1
	}

	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)

	var outBuf bytes.Buffer
	outMime := "image/png"
	if format == "jpeg" || isJpeg {
		outMime = "image/jpeg"
		if err := jpeg.Encode(&outBuf, dst, &jpeg.Options{Quality: 85}); err != nil {
			data, _ := os.ReadFile(path)
			return data, mime
		}
	} else {
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&outBuf, dst); err != nil {
			data, _ := os.ReadFile(path)
			return data, mime
		}
	}

	optBytes := outBuf.Bytes()
	// Cache to disk silently (ignore error if directory is not writable)
	_ = os.WriteFile(cachePath, optBytes, 0644)

	return optBytes, outMime
}

// imageToDataURI reads an image from the filesystem, optimizes it to print-ready dimensions,
// and returns a base64 data URI. Returns "" if path is empty or file does not exist.
func imageToDataURI(path string) template.URL {
	if path == "" {
		return ""
	}
	data, mime := optimizeImageForDoc(path, 500)
	if len(data) == 0 {
		return ""
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	return template.URL("data:" + mime + ";base64," + encoded)
}

// strVal safely extracts a string value from a map[string]interface{}
func strVal(data map[string]interface{}, key string) string {
	v, ok := data[key]
	if !ok || v == nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

// renderQuotationHTML renders the quotation HTML template with the given data.
func renderQuotationHTML(docNumber, status string, data map[string]interface{}) (string, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "quotation.html")
	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return "", err
	}

	// Build the flat string data map
	keys := []string{
		"seller_name", "seller_address", "seller_phone", "seller_email",
		"seller_tax_slot1_label", "seller_tax_slot1_value",
		"seller_tax_slot2_label", "seller_tax_slot2_value",
		"seller_tax_slot3_label", "seller_tax_slot3_value",
		"buyer_name", "buyer_address", "buyer_country",
		"buyer_contact_name", "buyer_phone", "buyer_email",
		"buyer_tax_label", "buyer_tax_id",
		"date", "valid_until", "validity",
		"rfq_quantity", "rfq_unit", "rfq_quality",
		"product_name", "origin_country", "quality_grade", "technical_specifications",
		"hs_code", "estimated_qty", "estimated_qty_unit",
		"unit_price", "total_value", "currency",
		"incoterm", "port_of_loading", "payment_terms", "vessel_etd",
		"special_conditions",
		"firm_logo_path", "firm_signature_path", "firm_stamp_path",
		// Legacy field names from older snapshot format
		"seller_logo", "seller_signature", "seller_stamp",
	}
	d := make(map[string]string)
	for _, k := range keys {
		d[k] = strVal(data, k)
	}
	// Resolve legacy snapshot field names to canonical names
	if d["firm_logo_path"] == "" && d["seller_logo"] != "" {
		d["firm_logo_path"] = d["seller_logo"]
	}
	if d["firm_signature_path"] == "" && d["seller_signature"] != "" {
		d["firm_signature_path"] = d["seller_signature"]
	}
	if d["firm_stamp_path"] == "" && d["seller_stamp"] != "" {
		d["firm_stamp_path"] = d["seller_stamp"]
	}
	if d["currency"] == "" {
		d["currency"] = "USD"
	}
	// 'validity' is the key used by the QuotationGenerator; 'valid_until' is what the template uses.
	if d["valid_until"] == "" && d["validity"] != "" {
		d["valid_until"] = d["validity"]
	}
	if d["valid_until"] == "" {
		d["valid_until"] = "30 Days"
	}

	tplData := quotationTplData{
		DocNumber:        docNumber,
		IsDraft:          status != "final" && status != "finalized",
		LogoDataURI:      imageToDataURI(d["firm_logo_path"]),
		SignatureDataURI: imageToDataURI(d["firm_signature_path"]),
		StampDataURI:     imageToDataURI(d["firm_stamp_path"]),
		D:                d,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, &tplData); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// GenerateQuotationPDFWithChrome renders the Quotation HTML template and
// uses a headless Chrome instance to convert it to a PDF efficiently.
func GenerateQuotationPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	htmlContent, err := renderQuotationHTML(docNumber, status, data)
	if err != nil {
		return nil, err
	}

	var pdfBuffer []byte

	// Create a new browser tab/context for this request
	ctx, cancelChrome := createChromeContext()
	defer cancelChrome()

	// Wait up to 10 seconds for rendering
	ctx, cancelTimeout := context.WithTimeout(ctx, 10*time.Second)
	defer cancelTimeout()

	// Write HTML to a temporary file because data URIs have size limits in Chrome
	tmpHTMLFile, err := os.CreateTemp("", "quotation-*.html")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp html: %w", err)
	}
	defer os.Remove(tmpHTMLFile.Name())

	if _, err := tmpHTMLFile.WriteString(htmlContent); err != nil {
		tmpHTMLFile.Close()
		return nil, err
	}
	tmpHTMLFile.Close()

	fileURL := "file://" + tmpHTMLFile.Name()

	err = chromedp.Run(ctx,
		chromedp.Navigate(fileURL),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed: %w", err)
	}

	return pdfBuffer, nil
}








// renderProformaInvoiceHTML renders the proforma invoice HTML template with the given data.
func renderProformaInvoiceHTML(docNumber, status string, data map[string]interface{}) (string, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "proforma_invoice.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "proforma_invoice.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return "", err
	}

	keys := []string{
		"seller_name", "seller_address", "seller_phone", "seller_email",
		"seller_tax_slot1_label", "seller_tax_slot1_value",
		"seller_tax_slot2_label", "seller_tax_slot2_value",
		"seller_tax_slot3_label", "seller_tax_slot3_value",
		"buyer_name", "buyer_address", "buyer_country",
		"buyer_contact_name", "buyer_phone", "buyer_email",
		"buyer_tax_label", "buyer_tax_id",
		"date", "valid_until", "validity",
		"rfq_quantity", "rfq_unit", "rfq_quality",
		"product_name", "origin_country", "quality_grade", "technical_specifications",
		"hs_code", "estimated_qty", "estimated_qty_unit",
		"unit_price", "total_value", "currency",
		"incoterm", "port_of_loading", "payment_terms", "vessel_etd",
		"special_conditions",
		"firm_logo_path", "firm_signature_path", "firm_stamp_path",
		"seller_logo", "seller_signature", "seller_stamp",
	}
	d := make(map[string]string)
	for _, k := range keys {
		d[k] = strVal(data, k)
	}
	for k, v := range data {
		if s, ok := v.(string); ok && d[k] == "" {
			d[k] = s
		}
	}
	if d["firm_logo_path"] == "" && d["seller_logo"] != "" {
		d["firm_logo_path"] = d["seller_logo"]
	}
	if d["firm_signature_path"] == "" && d["seller_signature"] != "" {
		d["firm_signature_path"] = d["seller_signature"]
	}
	if d["firm_stamp_path"] == "" && d["seller_stamp"] != "" {
		d["firm_stamp_path"] = d["seller_stamp"]
	}
	if d["currency"] == "" {
		d["currency"] = "USD"
	}
	if d["valid_until"] == "" && d["validity"] != "" {
		d["valid_until"] = d["validity"]
	}
	if d["valid_until"] == "" {
		d["valid_until"] = "30 Days"
	}

	tplData := quotationTplData{
		DocNumber:        docNumber,
		IsDraft:          status != "final" && status != "finalized",
		LogoDataURI:      imageToDataURI(d["firm_logo_path"]),
		SignatureDataURI: imageToDataURI(d["firm_signature_path"]),
		StampDataURI:     imageToDataURI(d["firm_stamp_path"]),
		D:                d,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, &tplData); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// GenerateProformaInvoicePDFWithChrome renders the Proforma Invoice HTML template and
// uses a headless Chrome instance to convert it to a PDF efficiently.
func GenerateProformaInvoicePDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	htmlContent, err := renderProformaInvoiceHTML(docNumber, status, data)
	if err != nil {
		return nil, err
	}

	var pdfBuffer []byte

	// Create a new browser tab/context for this request
	ctx, cancelChrome := createChromeContext()
	defer cancelChrome()

	// Wait up to 10 seconds for rendering
	ctx, cancelTimeout := context.WithTimeout(ctx, 10*time.Second)
	defer cancelTimeout()

	// Write HTML to a temporary file because data URIs have size limits in Chrome
	tmpHTMLFile, err := os.CreateTemp("", "proforma-*.html")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp html: %w", err)
	}
	defer os.Remove(tmpHTMLFile.Name())

	if _, err := tmpHTMLFile.WriteString(htmlContent); err != nil {
		tmpHTMLFile.Close()
		return nil, err
	}
	tmpHTMLFile.Close()

	fileURL := "file://" + tmpHTMLFile.Name()

	err = chromedp.Run(ctx,
		chromedp.Navigate(fileURL),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed: %w", err)
	}

	return pdfBuffer, nil
}








// GenerateSPAPDFWithChrome renders the SPA HTML template and
// converts it to a PDF using headless Chrome.
func GenerateSPAPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	htmlContent, err := renderSPAHTML(docNumber, status, data)
	if err != nil {
		return nil, fmt.Errorf("failed to render SPA HTML: %w", err)
	}

	var pdfBuffer []byte

	// Create a new browser tab/context for this request
	ctx, cancelChrome := createChromeContext()
	defer cancelChrome()

	ctx, cancelTimeout := context.WithTimeout(ctx, 10*time.Second)
	defer cancelTimeout()

	// Write HTML to a temporary file because data URIs have size limits in Chrome
	tmpHTMLFile, err := os.CreateTemp("", "spa-*.html")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp html: %w", err)
	}
	defer os.Remove(tmpHTMLFile.Name())

	if _, err := tmpHTMLFile.WriteString(htmlContent); err != nil {
		tmpHTMLFile.Close()
		return nil, err
	}
	tmpHTMLFile.Close()

	fileURL := "file://" + tmpHTMLFile.Name()

	err = chromedp.Run(ctx,
		chromedp.Navigate(fileURL),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithMarginTop(0.79).
				WithMarginBottom(0.79).
				WithMarginLeft(0.79).
				WithMarginRight(0.79).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed for SPA: %w", err)
	}

	return pdfBuffer, nil
}




func renderSPAHTML(docNumber, status string, rawData map[string]interface{}) (string, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "spa_contract.html")
	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return "", err
	}

	dataMap := make(map[string]string)
	for k, v := range rawData {
		if s, ok := v.(string); ok {
			dataMap[k] = s
		} else {
			dataMap[k] = fmt.Sprintf("%v", v)
		}
	}

	firmLogoPath := dataMap["firm_logo_path"]
	if firmLogoPath == "" {
		firmLogoPath = dataMap["seller_logo"]
	}
	firmStampPath := dataMap["firm_stamp_path"]
	if firmStampPath == "" {
		firmStampPath = dataMap["seller_stamp"]
	}
	firmSigPath := dataMap["firm_signature_path"]
	if firmSigPath == "" {
		firmSigPath = dataMap["seller_signature"]
	}

	var additionalClauses []AdditionalClause
	if clausesRaw, ok := rawData["AdditionalClauses"].([]models.SpaClauseOverride); ok {
		for _, override := range clausesRaw {
			additionalClauses = append(additionalClauses, AdditionalClause{
				Title:   override.ClauseTitle,
				Content: template.HTML(override.ContentHTML),
			})
		}
	}

	tplData := &quotationTplData{
		DocNumber:        docNumber,
		IsDraft:          status != "final" && status != "finalized",
		LogoDataURI:      imageToDataURI(firmLogoPath),
		SignatureDataURI: imageToDataURI(firmSigPath),
		StampDataURI:     imageToDataURI(firmStampPath),
		D:                dataMap,
		AdditionalClauses: additionalClauses,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, tplData); err != nil {
		return "", err
	}

	return buf.String(), nil
}


// GeneratePackingListPDFWithChrome renders the Packing List HTML template and
// uses a headless Chrome instance to convert it to a PDF efficiently.
func GeneratePackingListPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "packing_list.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "packing_list.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	keys := []string{
		"seller_name", "seller_address", "seller_phone", "seller_email",
		"seller_tax_slot1_label", "seller_tax_slot1_value", "seller_tax_slot2_label", "seller_tax_slot2_value",
		"buyer_name", "buyer_address", "buyer_country", "buyer_contact_name", "buyer_phone", "buyer_email", "buyer_tax_id",
		"consignee_name", "consignee_address", "consignee_phone", "consignee_contact",
		"buyer_if_not_consignee",
		"date", "product_name", "hs_code", "origin_country", "country_of_origin", "country_of_destination",
		"incoterm", "port_of_loading", "port_of_destination", 
		"method_of_dispatch", "type_of_shipment", "packing_summary", "date_of_departure", "final_destination",
		"vessel_etd", "estimated_shipment_date",
		"gross_weight", "net_weight", "total_packages", "package_type", "cbm", "dimensions_cm",
		"total_quantity", "quantity_unit",
		"number_of_packages", "gross_weight_kg", "net_weight_kg",
		"firm_logo_path", "firm_signature_path", "firm_stamp_path", "seller_logo", "seller_signature", "seller_stamp",
		"vessel_name", "voyage_number", "bl_awb_number", "bl_number", "container_number", "container_no", "seal_no", "container_type",
		"tare_weight", "stuffing_location", "vgm", "vgm_method",
		"shipping_marks", "traceability_clause", "traceability_ref", "traceability_mode", "certification_text", "weight_unit",
		"seller_regulatory_permits", "importer_regulatory_permits", "deal_regulatory_permits", "preferential_coo_ref", "regulatory_permits_clause",
		"partial_shipment_label", "doc_number", "invoice_reference", "export_invoice_no", "invoice_date", "export_invoice_date",
		"notify_party", "notify_party_name", "notify_party_address", "also_notify_name", "also_notify_address",
		"lc_number", "contract_reference", "purchase_order_ref", "buyer_reference", "transport_doc_label", "vessel_label",
		"signatory_company", "signatory_name", "signatory_designation",
	}
	d := make(map[string]string)
	for _, k := range keys {
		d[k] = strVal(data, k)
	}
	if d["firm_logo_path"] == "" && d["seller_logo"] != "" { d["firm_logo_path"] = d["seller_logo"] }
	if d["firm_logo_path"] == "" && d["company_logo_path"] != "" { d["firm_logo_path"] = d["company_logo_path"] }
	if d["firm_signature_path"] == "" && d["seller_signature"] != "" { d["firm_signature_path"] = d["seller_signature"] }
	if d["firm_signature_path"] == "" && d["signature_path"] != "" { d["firm_signature_path"] = d["signature_path"] }
	if d["firm_stamp_path"] == "" && d["seller_stamp"] != "" { d["firm_stamp_path"] = d["seller_stamp"] }
	if d["firm_stamp_path"] == "" && d["company_stamp_path"] != "" { d["firm_stamp_path"] = d["company_stamp_path"] }
	if d["firm_stamp_path"] == "" && d["firm_seal_path"] != "" { d["firm_stamp_path"] = d["firm_seal_path"] }

	pm := strings.ToUpper(strVal(data, "payment_method") + " " + strVal(data, "payment_terms"))
	if strings.Contains(pm, "LC") || strings.Contains(pm, "LETTER OF CREDIT") || strings.Contains(pm, "L/C") {
		d["is_lc"] = "true"
	}

	var containers []map[string]interface{}
	if c, ok := data["containers"].([]map[string]interface{}); ok {
		containers = c
	} else if cSlice, ok := data["containers"].([]interface{}); ok {
		for _, it := range cSlice {
			if m, ok := it.(map[string]interface{}); ok {
				containers = append(containers, m)
			}
		}
	}
	var lineItems []map[string]interface{}
	if li, ok := data["line_items"].([]map[string]interface{}); ok {
		lineItems = li
	} else if liSlice, ok := data["line_items"].([]interface{}); ok {
		for _, it := range liSlice {
			if m, ok := it.(map[string]interface{}); ok {
				lineItems = append(lineItems, m)
			}
		}
	}

	contPages, contCols, contTotal := decodeContinuationScheduleFromRaw(data)

	tplData := packingListTplData{
		DocNumber:              docNumber,
		IsDraft:                status != "final" && status != "finalized",
		LogoDataURI:            imageToDataURI(d["firm_logo_path"]),
		SignatureDataURI:       imageToDataURI(d["firm_signature_path"]),
		StampDataURI:           imageToDataURI(d["firm_stamp_path"]),
		D:                      d,
		Containers:             containers,
		LineItems:              lineItems,
		ContinuationPages:      contPages,
		TraceabilityCols:       contCols,
		TraceabilityTotalItems: contTotal,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, &tplData); err != nil {
		return nil, err
	}
	htmlContent := buf.String()

	// Create Chrome PDF
	var pdfBuffer []byte
	ctx, cancelChrome := createChromeContext()
	defer cancelChrome()

	ctx, cancelTimeout := context.WithTimeout(ctx, 10*time.Second)
	defer cancelTimeout()

	tmpHTMLFile, err := os.CreateTemp("", "packinglist-*.html")
	if err != nil { return nil, err }
	defer os.Remove(tmpHTMLFile.Name())

	if _, err := tmpHTMLFile.WriteString(htmlContent); err != nil {
		tmpHTMLFile.Close()
		return nil, err
	}
	tmpHTMLFile.Close()

	fileURL := "file://" + tmpHTMLFile.Name()

	err = chromedp.Run(ctx,
		chromedp.Navigate(fileURL),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithMarginTop(0).WithMarginBottom(0).WithMarginLeft(0).WithMarginRight(0).
				Do(ctx)
			if err != nil { return err }
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed: %w", err)
	}

	return pdfBuffer, nil
}








// GenerateShippingInstructionsPDFWithChrome renders the Shipping Instructions HTML template and
// uses a headless Chrome instance to convert it to a PDF efficiently.
func GenerateShippingInstructionsPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "shipping_instructions.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "shipping_instructions.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	keys := []string{
		"seller_name", "seller_address", "seller_tax_slot1_label", "seller_tax_slot1_value",
		"seller_tax_slot2_label", "seller_tax_slot2_value",
		"forwarder_name", "shipper_name", "shipper_address",
		"consignee_name", "consignee_address", "buyer_name", "buyer_address",
		"notify_party_name", "notify_party_address", "also_notify_name", "also_notify_address",
		"vessel_name", "voyage_no", "voyage_number", "port_loading", "port_discharge", "freight_terms",
		"place_of_receipt", "place_of_delivery", "final_destination", "freight_payable_at",
		"bl_type", "bl_type_negotiable", "bl_type_waybill", "is_lc", "is_hazardous", "service_contract_number",
		"un_number", "imdg_class", "packing_group", "dg_proper_shipping_name", "dg_emergency_contact",
		"incoterm", "incoterms",
		"container_no", "container_number", "seal_no", "container_type", "stuffing_location",
		"vgm", "vgm_method", "tare_weight", "dg_declaration",
		"shipping_marks", "product_name", "hs_code", "technical_specifications",
		"total_packages", "package_type", "quantity", "unit", "gross_weight", "net_weight", "cbm", "dimensions_cm",
		"special_instructions", "signatory_name", "date", "booking_number", "invoice_reference", "doc_number",
		"firm_logo_path", "firm_signature_path", "firm_stamp_path", "seller_logo", "seller_signature", "seller_stamp",
	}
	d := make(map[string]string)
	for k, v := range data {
		if s, ok := v.(string); ok {
			d[k] = s
		} else if v != nil {
			d[k] = fmt.Sprintf("%v", v)
		}
	}
	for _, k := range keys {
		if _, ok := d[k]; !ok {
			d[k] = strVal(data, k)
		}
	}
	if d["firm_logo_path"] == "" && d["seller_logo"] != "" { d["firm_logo_path"] = d["seller_logo"] }
	if d["firm_logo_path"] == "" && d["company_logo_path"] != "" { d["firm_logo_path"] = d["company_logo_path"] }
	if d["firm_signature_path"] == "" && d["seller_signature"] != "" { d["firm_signature_path"] = d["seller_signature"] }
	if d["firm_signature_path"] == "" && d["signature_path"] != "" { d["firm_signature_path"] = d["signature_path"] }
	if d["firm_stamp_path"] == "" && d["seller_stamp"] != "" { d["firm_stamp_path"] = d["seller_stamp"] }
	if d["firm_stamp_path"] == "" && d["company_stamp_path"] != "" { d["firm_stamp_path"] = d["company_stamp_path"] }
	if d["firm_stamp_path"] == "" && d["firm_seal_path"] != "" { d["firm_stamp_path"] = d["firm_seal_path"] }

	pm := strings.ToUpper(strVal(data, "payment_method") + " " + strVal(data, "payment_terms"))
	if strings.Contains(pm, "LC") || strings.Contains(pm, "LETTER OF CREDIT") || strings.Contains(pm, "L/C") {
		d["is_lc"] = "true"
	}

	if d["total_packages"] == "" || d["total_packages"] == "—" {
		if d["quantity"] != "" && d["quantity"] != "—" {
			d["total_packages"] = d["quantity"]
		}
	}

	if d["tare_weight"] == "" || d["tare_weight"] == "—" {
		tare := 2200.0
		if strings.Contains(strings.ToLower(d["container_type"]), "40") {
			tare = 3800.0
		}
		d["tare_weight"] = fmt.Sprintf("%.1f KG", tare)
	}
	if d["vgm"] == "" || d["vgm"] == "—" || d["vgm"] == "Method 2 Est." {
		var gw float64
		fmt.Sscanf(d["gross_weight"], "%f", &gw)
		var tare float64
		fmt.Sscanf(d["tare_weight"], "%f", &tare)
		if gw > 0 && tare > 0 {
			d["vgm"] = fmt.Sprintf("%.3f KG", gw+tare)
		} else {
			d["vgm"] = "Method 2 Est."
		}
	}
	if d["consignee_address"] == "" || d["consignee_address"] == "—" {
		if d["buyer_address"] != "" && d["buyer_address"] != "—" {
			d["consignee_address"] = d["buyer_address"]
		}
	}
	if d["cbm"] != "" && d["cbm"] != "—" {
		d["cbm"] = strings.TrimSpace(strings.ReplaceAll(d["cbm"], "CBM", ""))
	}

	var rawContainers []map[string]interface{}
	if c, ok := data["containers"].([]map[string]interface{}); ok {
		rawContainers = c
	} else if cSlice, ok := data["containers"].([]interface{}); ok {
		for _, it := range cSlice {
			if m, ok := it.(map[string]interface{}); ok {
				rawContainers = append(rawContainers, m)
			}
		}
	}

	var containers []map[string]interface{}
	for _, item := range rawContainers {
		cont := make(map[string]interface{})
		for k, v := range item {
			cont[k] = v
		}
		if len(rawContainers) == 1 {
			if pkgs, ok := cont["packages"].(string); !ok || pkgs == "" || pkgs == "—" {
				if tp := d["total_packages"]; tp != "" && tp != "—" {
					cont["packages"] = tp
				}
			}
		}
		if tw, ok := cont["tare_weight"].(string); ok && tw != "" && tw != "—" {
			if !strings.Contains(strings.ToUpper(tw), "KG") {
				cont["tare_weight"] = tw + " KG"
			}
		} else if twNum, ok := cont["tare_weight"].(float64); ok && twNum > 0 {
			cont["tare_weight"] = fmt.Sprintf("%.0f KG", twNum)
		}
		var contGW, contTW float64
		if gw, ok := cont["gross_weight"].(string); ok {
			fmt.Sscanf(gw, "%f", &contGW)
		} else if gwNum, ok := cont["gross_weight"].(float64); ok {
			contGW = gwNum
		}
		if tw, ok := cont["tare_weight"].(string); ok {
			fmt.Sscanf(tw, "%f", &contTW)
		} else if twNum, ok := cont["tare_weight"].(float64); ok {
			contTW = twNum
		}
		if contGW > 0 && contTW > 0 && (cont["vgm"] == nil || cont["vgm"] == "" || cont["vgm"] == "—" || cont["vgm"] == "Method 2 Est.") {
			cont["vgm"] = fmt.Sprintf("%.3f KG", contGW+contTW)
		}
		if vgm, ok := cont["vgm"].(string); ok && vgm != "" && vgm != "—" && !strings.Contains(vgm, "Method") {
			if !strings.Contains(strings.ToUpper(vgm), "KG") {
				cont["vgm"] = vgm + " KG"
			}
		}
		if gw, ok := cont["gross_weight"].(string); ok && gw != "" && gw != "—" {
			if !strings.Contains(strings.ToUpper(gw), "KG") {
				cont["gross_weight"] = gw + " KG"
			}
		}
		if nw, ok := cont["net_weight"].(string); ok && nw != "" && nw != "—" {
			if !strings.Contains(strings.ToUpper(nw), "KG") {
				cont["net_weight"] = nw + " KG"
			}
		}
		if cbm, ok := cont["cbm"].(string); ok && cbm != "" && cbm != "—" {
			cont["cbm"] = strings.TrimSpace(strings.ReplaceAll(cbm, "CBM", ""))
		}
		containers = append(containers, cont)
	}

	var lineItems []map[string]interface{}
	if li, ok := data["line_items"].([]map[string]interface{}); ok {
		lineItems = li
	} else if liSlice, ok := data["line_items"].([]interface{}); ok {
		for _, it := range liSlice {
			if m, ok := it.(map[string]interface{}); ok {
				lineItems = append(lineItems, m)
			}
		}
	}

	tplData := shippingInstructionsTplData{
		DocNumber:        docNumber,
		IsDraft:          status != "final" && status != "finalized",
		LogoDataURI:      imageToDataURI(d["firm_logo_path"]),
		SignatureDataURI: imageToDataURI(d["firm_signature_path"]),
		StampDataURI:     imageToDataURI(d["firm_stamp_path"]),
		D:                d,
		Containers:       containers,
		LineItems:        lineItems,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, &tplData); err != nil {
		return nil, err
	}
	htmlContent := buf.String()

	// Create Chrome PDF
	var pdfBuffer []byte
	ctx, cancelChrome := createChromeContext()
	defer cancelChrome()

	ctx, cancelTimeout := context.WithTimeout(ctx, 10*time.Second)
	defer cancelTimeout()

	tmpHTMLFile, err := os.CreateTemp("", "shippinginstructions-*.html")
	if err != nil { return nil, err }
	defer os.Remove(tmpHTMLFile.Name())

	if _, err := tmpHTMLFile.WriteString(htmlContent); err != nil {
		tmpHTMLFile.Close()
		return nil, err
	}
	tmpHTMLFile.Close()

	fileURL := "file://" + tmpHTMLFile.Name()

	err = chromedp.Run(ctx,
		chromedp.Navigate(fileURL),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithMarginTop(0).WithMarginBottom(0).WithMarginLeft(0).WithMarginRight(0).
				Do(ctx)
			if err != nil { return err }
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed: %w", err)
	}

	return pdfBuffer, nil
}








// GenerateSLIPDFWithChrome renders the Shipper's Letter of Instruction HTML template and
// uses a headless Chrome instance to convert it to a PDF efficiently.
func GenerateSLIPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "sli.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "sli.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	d := make(map[string]string)
	for k, v := range data {
		if s, ok := v.(string); ok {
			d[k] = s
		} else if v != nil {
			d[k] = fmt.Sprintf("%v", v)
		}
	}

	if d["firm_logo_path"] == "" && d["seller_logo"] != "" { d["firm_logo_path"] = d["seller_logo"] }
	if d["firm_logo_path"] == "" && d["company_logo_path"] != "" { d["firm_logo_path"] = d["company_logo_path"] }
	if d["firm_signature_path"] == "" && d["seller_signature"] != "" { d["firm_signature_path"] = d["seller_signature"] }
	if d["firm_signature_path"] == "" && d["signature_path"] != "" { d["firm_signature_path"] = d["signature_path"] }
	if d["firm_stamp_path"] == "" && d["seller_stamp"] != "" { d["firm_stamp_path"] = d["seller_stamp"] }
	if d["firm_stamp_path"] == "" && d["company_stamp_path"] != "" { d["firm_stamp_path"] = d["company_stamp_path"] }
	if d["firm_stamp_path"] == "" && d["firm_seal_path"] != "" { d["firm_stamp_path"] = d["firm_seal_path"] }

	tplData := sliTplData{
		DocNumber:        docNumber,
		IsDraft:          status != "final" && status != "finalized",
		LogoDataURI:      imageToDataURI(d["firm_logo_path"]),
		SignatureDataURI: imageToDataURI(d["firm_signature_path"]),
		StampDataURI:     imageToDataURI(d["firm_stamp_path"]),
		D:                d,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, &tplData); err != nil {
		return nil, err
	}
	htmlContent := buf.String()

	// Create Chrome PDF
	var pdfBuffer []byte
	ctx, cancelChrome := createChromeContext()
	defer cancelChrome()

	ctx, cancelTimeout := context.WithTimeout(ctx, 10*time.Second)
	defer cancelTimeout()

	tmpHTMLFile, err := os.CreateTemp("", "sli-*.html")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmpHTMLFile.Name())

	if _, err := tmpHTMLFile.WriteString(htmlContent); err != nil {
		tmpHTMLFile.Close()
		return nil, err
	}
	tmpHTMLFile.Close()

	fileURL := "file://" + tmpHTMLFile.Name()

	err = chromedp.Run(ctx,
		chromedp.Navigate(fileURL),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithMarginTop(0).WithMarginBottom(0).WithMarginLeft(0).WithMarginRight(0).
				Do(ctx)
			if err != nil { return err }
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed: %w", err)
	}

	return pdfBuffer, nil
}








// GenerateDangerousGoodsDeclarationPDFWithChrome renders the IMO Multimodal Dangerous Goods HTML template and
// uses a headless Chrome instance to convert it to a PDF efficiently.
func GenerateDangerousGoodsDeclarationPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "dangerous_goods_declaration.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "dangerous_goods_declaration.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	keys := []string{
		"doc_number", "date", "shipper_name", "shipper_address", "shipper_contact",
		"consignee_name", "consignee_address", "forwarder_name", "booking_number",
		"vessel_voyage", "port_of_loading", "port_of_discharge",
		"container_number", "seal_no", "container_type", "tare_weight", "marine_pollutant",
		"statutory_imdg_string", "dg_proper_shipping_name", "imdg_class", "packing_group", "flash_point",
		"packages_display", "gross_weight", "net_dg_quantity", "cbm",
		"box20_cpc_clause", "box22_shippers_declaration", "seller_signature", "seller_stamp",
		"dg_emergency_contact", "firm_logo_path", "seller_logo",
	}
	d := make(map[string]string)
	for k, v := range data {
		if s, ok := v.(string); ok {
			d[k] = s
		} else if v != nil {
			d[k] = fmt.Sprintf("%v", v)
		}
	}
	for _, k := range keys {
		if _, ok := d[k]; !ok {
			d[k] = strVal(data, k)
		}
	}

	if d["firm_logo_path"] == "" && d["seller_logo"] != "" {
		d["firm_logo_path"] = d["seller_logo"]
	}
	if d["seller_signature"] == "" && d["firm_signature_path"] != "" {
		d["seller_signature"] = d["firm_signature_path"]
	}
	if d["seller_stamp"] == "" && d["firm_stamp_path"] != "" {
		d["seller_stamp"] = d["firm_stamp_path"]
	}

	templateData := struct {
		DocNumber string
		Status    string
		D         map[string]string
	}{
		DocNumber: docNumber,
		Status:    status,
		D:         d,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, templateData); err != nil {
		return nil, err
	}
	htmlContent := buf.String()

	// Chrome Headless conversion
	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()

	ctx, cancelTimeout := context.WithTimeout(ctx, 10*time.Second)
	defer cancelTimeout()

	tmpHTMLFile, err := os.CreateTemp("", "dgd-*.html")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmpHTMLFile.Name())

	if _, err := tmpHTMLFile.WriteString(htmlContent); err != nil {
		tmpHTMLFile.Close()
		return nil, err
	}
	tmpHTMLFile.Close()

	fileURL := "file://" + tmpHTMLFile.Name()
	var pdfBuffer []byte

	err = chromedp.Run(ctx,
		chromedp.Navigate(fileURL),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithMarginTop(0).WithMarginBottom(0).WithMarginLeft(0).WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed: %w", err)
	}

	return pdfBuffer, nil
}








// GenerateCoOPDFWithChrome renders the UN/ECE Aligned Certificate of Origin HTML template
// and uses a headless Chrome instance to convert it to a crisp vector A4 PDF.
func GenerateCoOPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "coo.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "coo.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	d := make(map[string]string)
	for k, v := range data {
		if s, ok := v.(string); ok {
			d[k] = s
		} else if v != nil {
			d[k] = fmt.Sprintf("%v", v)
		}
	}

	// UN/ECE Intelligent Logistics & Trade Finance Field Fallbacks
	if d["method_of_dispatch"] == "" {
		if d["transport_mode"] != "" {
			d["method_of_dispatch"] = d["transport_mode"]
		} else {
			d["method_of_dispatch"] = "Ocean Freight"
		}
	}
	if d["type_of_shipment"] == "" {
		if d["container_number"] != "" || d["container_no"] != "" {
			d["type_of_shipment"] = "FCL (Full Container Load)"
		} else {
			d["type_of_shipment"] = "LCL / Break Bulk"
		}
	}
	if d["voyage_number"] == "" && d["voyage_no"] != "" {
		d["voyage_number"] = d["voyage_no"]
	}
	if d["date_of_departure"] == "" {
		d["date_of_departure"] = d["date"]
	}
	if d["final_destination"] == "" {
		if d["destination_port"] != "" {
			d["final_destination"] = d["destination_port"] + ", " + d["destination_country"]
		} else {
			d["final_destination"] = d["destination_country"]
		}
	}
	if d["buyer_not_consignee"] == "" {
		if d["consignee_name"] != "" && d["buyer_name"] != "" && d["consignee_name"] != d["buyer_name"] {
			d["buyer_not_consignee"] = d["buyer_name"] + ", " + d["buyer_address"]
		} else {
			d["buyer_not_consignee"] = "SAME AS CONSIGNEE"
		}
	}
	if d["lc_number"] == "" {
		if d["payment_reference"] != "" {
			d["lc_number"] = d["payment_reference"]
		} else {
			d["lc_number"] = "N/A - Direct T/T"
		}
	}
	if d["produced_at"] == "" {
		if d["origin_country"] != "" {
			d["produced_at"] = d["origin_country"]
		} else if d["seller_country"] != "" {
			d["produced_at"] = d["seller_country"]
		} else {
			d["produced_at"] = "INDIA"
		}
	}
	if d["chamber_name"] == "" {
		d["chamber_name"] = "Chamber of Commerce & Industry"
	}

	logoURI := imageToDataURI(d["firm_logo_path"])
	if logoURI == "" {
		logoURI = imageToDataURI(d["seller_logo"])
	}
	sigURI := imageToDataURI(d["firm_signature_path"])
	stampURI := imageToDataURI(d["firm_stamp_path"])
	if stampURI == "" {
		stampURI = imageToDataURI(d["firm_seal_path"])
	}

	var containers []map[string]interface{}
	if rawContainers, ok := data["containers"]; ok && rawContainers != nil {
		if cList, ok := rawContainers.([]interface{}); ok {
			for _, item := range cList {
				if cMap, ok := item.(map[string]interface{}); ok {
					containers = append(containers, cMap)
				}
			}
		} else if cList, ok := rawContainers.([]map[string]interface{}); ok {
			containers = cList
		}
	}

	tplData := cooTplData{
		DocNumber:        docNumber,
		IsDraft:          status == "draft" || status == "superseded_draft",
		LogoDataURI:      logoURI,
		SignatureDataURI: sigURI,
		StampDataURI:     stampURI,
		D:                d,
		Containers:       containers,
	}

	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, tplData); err != nil {
		return nil, fmt.Errorf("template execution failed: %w", err)
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var pdfBuffer []byte
	htmlContent := htmlBuf.String()

	err = chromedp.Run(ctx,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(ctx)
		}),
		chromedp.WaitReady("body"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed: %w", err)
	}

	return pdfBuffer, nil
}









type solasVgmTplData struct {
	DocNumber string
	Status    string
	D         map[string]interface{}
}



func GenerateSolasVgmPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "solas_vgm.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "solas_vgm.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	// Logo / Stamp fallbacks
	if data["firm_logo_path"] == nil || data["firm_logo_path"] == "" {
		if data["seller_logo"] != nil && data["seller_logo"] != "" {
			data["firm_logo_path"] = data["seller_logo"]
		}
	}
	if data["firm_logo_path"] != nil {
		if str, ok := data["firm_logo_path"].(string); ok && str != "" {
			data["firm_logo_path"] = imageToDataURI(str)
		}
	}

	tplData := solasVgmTplData{
		DocNumber: docNumber,
		Status:    status,
		D:         data,
	}

	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, tplData); err != nil {
		return nil, fmt.Errorf("template execution failed: %w", err)
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var pdfBuffer []byte
	htmlContent := htmlBuf.String()

	err = chromedp.Run(ctx,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(ctx)
		}),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed for SOLAS VGM: %w", err)
	}

	return pdfBuffer, nil
}






// GenerateCommercialInvoicePDFWithChrome renders the UN/ECE Aligned Commercial Invoice HTML template
// and uses a headless Chrome instance to convert it to a crisp vector A4 PDF.
func GenerateCommercialInvoicePDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "commercial_invoice.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "commercial_invoice.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	d := make(map[string]string)
	for k, v := range data {
		if s, ok := v.(string); ok {
			d[k] = s
		} else if v != nil {
			d[k] = fmt.Sprintf("%v", v)
		}
	}

	logoURI := imageToDataURI(d["firm_logo_path"])
	if logoURI == "" {
		logoURI = imageToDataURI(d["seller_logo"])
	}
	sigURI := imageToDataURI(d["firm_signature_path"])
	if sigURI == "" {
		sigURI = imageToDataURI(d["seller_signature"])
	}
	stampURI := imageToDataURI(d["firm_stamp_path"])
	if stampURI == "" {
		stampURI = imageToDataURI(d["seller_stamp"])
	}

	incoterm := strings.ToUpper(strings.TrimSpace(d["incoterm"]))
	freightText := d["freight_cost"]
	if freightText == "" {
		if incoterm == "CIF" || incoterm == "CFR" || incoterm == "DDP" || incoterm == "CPT" || incoterm == "CIP" {
			freightText = "Included per " + incoterm
		} else if incoterm == "FOB" || incoterm == "EXW" || incoterm == "FCA" || incoterm == "FAS" {
			freightText = "Freight Collect"
		} else {
			freightText = "As per contract"
		}
	}

	insuranceText := d["insurance_cost"]
	if insuranceText == "" {
		if incoterm == "CIF" || incoterm == "CIP" || incoterm == "DDP" {
			insuranceText = "Included per " + incoterm
		} else {
			insuranceText = "Covered by Buyer"
		}
	}

	isSplitTT := false
	if v, ok := data["is_split_tt"].(bool); ok && v {
		isSplitTT = true
	} else if d["is_split_tt"] == "true" || d["deposit_amount_formatted"] != "" {
		isSplitTT = true
	}

	depAmount := d["deposit_amount_formatted"]
	if depAmount == "" {
		depAmount = d["deposit_amount"]
	}
	if depAmount != "" && !strings.Contains(strings.ToUpper(depAmount), strings.ToUpper(d["currency"])) {
		depAmount = d["currency"] + " " + depAmount
	}
	d["display_deposit_amount"] = depAmount

	balAmount := d["balance_amount_formatted"]
	if balAmount == "" {
		balAmount = d["balance_amount"]
	}
	if balAmount != "" && !strings.Contains(strings.ToUpper(balAmount), strings.ToUpper(d["currency"])) {
		balAmount = d["currency"] + " " + balAmount
	}
	d["display_balance_amount"] = balAmount

	origin := d["origin_country"]
	if origin == "" {
		origin = d["seller_country_name"]
	}
	if origin == "" {
		origin = "United States of America"
	}
	d["origin_country"] = origin

	sellerCountry := d["seller_country_name"]
	if sellerCountry == "" {
		sellerCountry = d["seller_country"]
	}
	if sellerCountry == "" {
		sellerCountry = d["firm_country"]
	}
	if sellerCountry == "IN" {
		sellerCountry = "India"
	} else if sellerCountry == "US" {
		sellerCountry = "United States of America"
	} else if sellerCountry == "AE" {
		sellerCountry = "United Arab Emirates"
	}
	if sellerCountry == "" {
		sellerCountry = "India"
	}
	d["seller_country_display"] = sellerCountry

	if d["destination_country"] == "" {
		d["destination_country"] = d["buyer_country"]
	}

	if d["method_of_dispatch"] == "" {
		if d["transport_mode"] != "" {
			d["method_of_dispatch"] = d["transport_mode"]
		} else {
			d["method_of_dispatch"] = "Sea"
		}
	}

	if d["type_of_shipment"] == "" {
		if d["container_number"] != "" || d["container_no"] != "" {
			d["type_of_shipment"] = "FCL"
		} else {
			d["type_of_shipment"] = "LCL"
		}
	}

	if d["letter_of_credit_no"] == "" {
		if d["lc_number"] != "" {
			d["letter_of_credit_no"] = d["lc_number"]
		} else {
			d["letter_of_credit_no"] = "NA"
		}
	}

	if d["marine_cover_policy_no"] == "" {
		if d["insurance_policy_no"] != "" {
			d["marine_cover_policy_no"] = d["insurance_policy_no"]
		} else {
			d["marine_cover_policy_no"] = "NA"
		}
	}

	if d["buyer_not_consignee"] == "" {
		if d["buyer_name"] != "" && d["consignee_name"] != "" && d["buyer_name"] != d["consignee_name"] {
			d["buyer_not_consignee"] = d["buyer_name"] + "\n" + d["buyer_address"]
		} else {
			d["buyer_not_consignee"] = "SAME AS CONSIGNEE"
		}
	}

	payTerms := d["payment_terms"]
	if payTerms == "" {
		payTerms = d["payment_method"]
	}
	if payTerms == "" {
		payTerms = "TT Advance"
	}
	if isSplitTT {
		depPct := d["deposit_percent"]
		if depPct == "" {
			depPct = "30%"
		}
		d["terms_of_payment"] = fmt.Sprintf("%s DEPOSIT, BALANCE UPON BILL OF LADING (%s)", depPct, payTerms)
	} else {
		d["terms_of_payment"] = payTerms
	}

	if d["incoterms_full"] == "" {
		d["incoterms_full"] = strings.TrimSpace(d["incoterm"] + " " + d["port_of_loading"])
	}

	if d["actual_ship_date"] == "" {
		if d["date_of_departure"] != "" {
			d["actual_ship_date"] = d["date_of_departure"]
		} else {
			d["actual_ship_date"] = d["date"]
		}
	}

	if d["currency"] == "" {
		d["currency"] = "USD"
	}
	statutoryDecl := fmt.Sprintf("We hereby certify that this commercial invoice is true and correct, and that the value declared herein represents the actual price paid or payable for the goods described. We further certify that the goods originated in %s and comply with all applicable export regulations, sale contract terms, and UCP 600 standards.", origin)

	contPages, contCols, contTotal := decodeContinuationScheduleFromRaw(data)

	tplData := commercialInvoiceTplData{
		DocNumber:              docNumber,
		IsDraft:                status == "draft" || status == "superseded_draft",
		LogoDataURI:            logoURI,
		SignatureDataURI:       sigURI,
		StampDataURI:           stampURI,
		D:                      d,
		IsSplitTT:              isSplitTT,
		FreightText:            freightText,
		InsuranceText:          insuranceText,
		StatutoryDecl:          statutoryDecl,
		ContinuationPages:      contPages,
		TraceabilityCols:       contCols,
		TraceabilityTotalItems: contTotal,
	}

	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, tplData); err != nil {
		return nil, fmt.Errorf("template execution failed: %w", err)
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var pdfBuffer []byte
	htmlContent := htmlBuf.String()

	err = chromedp.Run(ctx,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(ctx)
		}),
		chromedp.WaitReady("body"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed: %w", err)
	}

	return pdfBuffer, nil
}










// GenerateNonDgDeclarationPDFWithChrome renders the carrier-aligned Non-DG Declaration HTML template
// and uses a headless Chrome instance to convert it to a crisp vector A4 PDF.
func GenerateNonDgDeclarationPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "nondg_declaration.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "nondg_declaration.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	d := make(map[string]string)
	for k, v := range data {
		if s, ok := v.(string); ok {
			d[k] = s
		} else if v != nil {
			d[k] = fmt.Sprintf("%v", v)
		}
	}

	logoURI := imageToDataURI(d["firm_logo_path"])
	if logoURI == "" {
		logoURI = imageToDataURI(d["seller_logo"])
	}
	sigURI := imageToDataURI(d["firm_signature_path"])
	if sigURI == "" {
		sigURI = imageToDataURI(d["seller_signature"])
	}
	stampURI := imageToDataURI(d["firm_stamp_path"])
	if stampURI == "" {
		stampURI = imageToDataURI(d["seller_stamp"])
	}

	if d["carrier_name"] == "" {
		d["carrier_name"] = "Mediterranean Shipping Company (MSC)"
	}
	if d["carrier_addressee"] == "" {
		d["carrier_addressee"] = fmt.Sprintf("The Master, Owners, and Authorized Agents of %s", d["carrier_name"])
	}
	if d["forwarder_name"] == "" {
		d["forwarder_name"] = "Local Port Documentation Desk"
	}
	if d["booking_number"] == "" {
		d["booking_number"] = d["bl_number"]
	}
	if d["booking_number"] == "" {
		d["booking_number"] = "BKG-" + docNumber
	}
	if d["container_seal"] == "" {
		cNo := d["container_no"]
		if cNo == "" {
			cNo = d["container_number"]
		}
		sNo := d["seal_no"]
		if sNo == "" {
			sNo = "TBC"
		}
		if cNo != "" {
			d["container_seal"] = fmt.Sprintf("%s / Seal: %s", cNo, sNo)
		} else {
			d["container_seal"] = "TBC (Upon Loading)"
		}
	}
	if d["container_type"] == "" {
		d["container_type"] = "40' High Cube (FCL)"
	}
	if d["packages_summary"] == "" {
		if d["number_of_packages"] != "" && d["package_type"] != "" {
			d["packages_summary"] = fmt.Sprintf("%s %s", d["number_of_packages"], d["package_type"])
		} else if d["total_packages"] != "" {
			d["packages_summary"] = fmt.Sprintf("%s Packages", d["total_packages"])
		} else {
			d["packages_summary"] = "1,000 Packages"
		}
	}
	if d["weights_summary"] == "" {
		gw := d["gross_weight"]
		if gw == "" {
			gw = d["gross_weight_kg"]
		}
		nw := d["net_weight"]
		if nw == "" {
			nw = d["net_weight_kg"]
		}
		if gw != "" && nw != "" {
			d["weights_summary"] = fmt.Sprintf("Gross: %s KG | Net: %s KG", gw, nw)
		} else if gw != "" {
			d["weights_summary"] = fmt.Sprintf("Gross: %s KG", gw)
		} else {
			d["weights_summary"] = "Gross: 50,100.00 KG | Net: 50,000.00 KG"
		}
	}
	if d["signatory_name"] == "" {
		d["signatory_name"] = d["shipper_name"] + " Authorized Representative"
	}
	if d["signatory_title"] == "" {
		d["signatory_title"] = "Authorized Signatory / Export Compliance Officer"
	}

	tplData := nonDgDeclarationTplData{
		DocNumber:        docNumber,
		IsDraft:          status == "draft" || status == "superseded_draft",
		LogoDataURI:      logoURI,
		SignatureDataURI: sigURI,
		StampDataURI:     stampURI,
		D:                d,
	}

	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, tplData); err != nil {
		return nil, fmt.Errorf("template execution failed: %w", err)
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var pdfBuffer []byte
	htmlContent := htmlBuf.String()

	err = chromedp.Run(ctx,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(ctx)
		}),
		chromedp.WaitReady("body"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed: %w", err)
	}

	return pdfBuffer, nil
}










// GenerateShippingBillDataSheetPDFWithChrome renders the ICEGATE-aligned Shipping Bill Data Sheet HTML template
// and uses a headless Chrome instance to convert it to a crisp vector A4 PDF.
func GenerateShippingBillDataSheetPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "shipping_bill_data_sheet.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "shipping_bill_data_sheet.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	d := make(map[string]interface{})
	for k, v := range data {
		d[k] = v
	}

	d["doc_number"] = docNumber
	d["status"] = status

	logoURI := imageToDataURI(strVal(d, "firm_logo_path"))
	if logoURI == "" {
		logoURI = imageToDataURI(strVal(d, "seller_logo"))
	}
	sigURI := imageToDataURI(strVal(d, "firm_signature_path"))
	if sigURI == "" {
		sigURI = imageToDataURI(strVal(d, "seller_signature"))
	}
	stampURI := imageToDataURI(strVal(d, "firm_stamp_path"))
	if stampURI == "" {
		stampURI = imageToDataURI(strVal(d, "seller_stamp"))
	}

	d["firm_logo_path"] = logoURI
	d["firm_signature_path"] = sigURI
	d["seller_signature"] = sigURI
	d["firm_stamp_path"] = stampURI
	d["seller_stamp"] = stampURI

	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, d); err != nil {
		return nil, fmt.Errorf("template execution failed: %w", err)
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var pdfBuffer []byte
	htmlContent := htmlBuf.String()

	err = chromedp.Run(ctx,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(ctx)
		}),
		chromedp.WaitReady("body"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed: %w", err)
	}

	return pdfBuffer, nil
}




// GenerateBeneficiaryCertificatePDFWithChrome renders the Beneficiary Certificate HTML template
// and uses a headless Chrome instance to convert it to a crisp vector A4 PDF.
func GenerateBeneficiaryCertificatePDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "beneficiary_certificate.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "beneficiary_certificate.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}




	d := make(map[string]interface{})
	for k, v := range data {
		d[k] = v
	}

	d["doc_number"] = docNumber
	d["status"] = status

	logoURI := imageToDataURI(strVal(d, "firm_logo_path"))
	if logoURI == "" {
		logoURI = imageToDataURI(strVal(d, "seller_logo"))
	}
	sigURI := imageToDataURI(strVal(d, "firm_signature_path"))
	if sigURI == "" {
		sigURI = imageToDataURI(strVal(d, "seller_signature"))
	}
	stampURI := imageToDataURI(strVal(d, "firm_stamp_path"))
	if stampURI == "" {
		stampURI = imageToDataURI(strVal(d, "seller_stamp"))
	}

	d["firm_logo_path"] = logoURI
	d["firm_signature_path"] = sigURI
	d["seller_signature"] = sigURI
	d["firm_stamp_path"] = stampURI
	d["seller_stamp"] = stampURI

	tplData := struct {
		DocNumber string
		Status    string
		D         map[string]interface{}
	}{
		DocNumber: docNumber,
		Status:    status,
		D:         d,
	}

	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, tplData); err != nil {
		return nil, fmt.Errorf("template execution failed: %w", err)
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var pdfBuffer []byte
	htmlContent := htmlBuf.String()

	err = chromedp.Run(ctx,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(ctx)
		}),
		chromedp.WaitReady("body"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed for Beneficiary Certificate: %w", err)
	}

	return pdfBuffer, nil
}




// GenerateISPM15PDFWithChrome renders the ISPM-15 Wood Packaging & Packing Declaration HTML template
// and uses a headless Chrome instance to convert it to a crisp vector A4 PDF.
func GenerateISPM15PDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "ispm15_declaration.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "ispm15_declaration.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	d := make(map[string]interface{})
	for k, v := range data {
		d[k] = v
	}

	d["doc_number"] = docNumber
	d["status"] = status

	logoURI := imageToDataURI(strVal(d, "firm_logo_path"))
	if logoURI == "" {
		logoURI = imageToDataURI(strVal(d, "seller_logo"))
	}
	sigURI := imageToDataURI(strVal(d, "firm_signature_path"))
	if sigURI == "" {
		sigURI = imageToDataURI(strVal(d, "seller_signature"))
	}
	stampURI := imageToDataURI(strVal(d, "firm_stamp_path"))
	if stampURI == "" {
		stampURI = imageToDataURI(strVal(d, "seller_stamp"))
	}

	d["firm_logo_path"] = logoURI
	d["firm_signature_path"] = sigURI
	d["seller_signature"] = sigURI
	d["firm_stamp_path"] = stampURI
	d["seller_stamp"] = stampURI

	tplData := struct {
		DocNumber string
		Status    string
		D         map[string]interface{}
	}{
		DocNumber: docNumber,
		Status:    status,
		D:         d,
	}

	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, tplData); err != nil {
		return nil, fmt.Errorf("template execution failed: %w", err)
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var pdfBuffer []byte
	htmlContent := htmlBuf.String()

	err = chromedp.Run(ctx,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(ctx)
		}),
		chromedp.WaitReady("body"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed for ISPM-15 Declaration: %w", err)
	}

	return pdfBuffer, nil
}




// GenerateWeightCertificatePDFWithChrome renders the Certificate of Weight and Measurement HTML template
// and uses a headless Chrome instance to convert it to a crisp vector A4 PDF.
func GenerateWeightCertificatePDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "weight_certificate.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "weight_certificate.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	d := make(map[string]interface{})
	for k, v := range data {
		d[k] = v
	}

	d["doc_number"] = docNumber
	d["status"] = status

	logoURI := imageToDataURI(strVal(d, "firm_logo_path"))
	if logoURI == "" {
		logoURI = imageToDataURI(strVal(d, "seller_logo"))
	}
	sigURI := imageToDataURI(strVal(d, "firm_signature_path"))
	if sigURI == "" {
		sigURI = imageToDataURI(strVal(d, "seller_signature"))
	}
	stampURI := imageToDataURI(strVal(d, "firm_stamp_path"))
	if stampURI == "" {
		stampURI = imageToDataURI(strVal(d, "seller_stamp"))
	}

	d["firm_logo_path"] = logoURI
	d["firm_signature_path"] = sigURI
	d["seller_signature"] = sigURI
	d["firm_stamp_path"] = stampURI
	d["seller_stamp"] = stampURI

	tplData := struct {
		DocNumber string
		Status    string
		D         map[string]interface{}
	}{
		DocNumber: docNumber,
		Status:    status,
		D:         d,
	}

	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, tplData); err != nil {
		return nil, fmt.Errorf("template execution failed for Weight Certificate: %w", err)
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var pdfBuffer []byte
	htmlContent := htmlBuf.String()

	err = chromedp.Run(ctx,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(ctx)
		}),
		chromedp.WaitReady("body"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed for Weight Certificate: %w", err)
	}

	return pdfBuffer, nil
}




// GenerateCertificateOfConformityPDFWithChrome renders the Certificate of Conformity HTML template
// and uses a headless Chrome instance to convert it to a crisp vector A4 PDF.
func GenerateCertificateOfConformityPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "certificate_of_conformity.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "certificate_of_conformity.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	d := make(map[string]interface{})
	for k, v := range data {
		d[k] = v
	}

	d["doc_number"] = docNumber
	d["status"] = status

	logoURI := imageToDataURI(strVal(d, "firm_logo_path"))
	if logoURI == "" {
		logoURI = imageToDataURI(strVal(d, "seller_logo"))
	}
	sigURI := imageToDataURI(strVal(d, "firm_signature_path"))
	if sigURI == "" {
		sigURI = imageToDataURI(strVal(d, "seller_signature"))
	}
	stampURI := imageToDataURI(strVal(d, "firm_stamp_path"))
	if stampURI == "" {
		stampURI = imageToDataURI(strVal(d, "seller_stamp"))
	}

	d["firm_logo_path"] = logoURI
	d["firm_signature_path"] = sigURI
	d["seller_signature"] = sigURI
	d["firm_stamp_path"] = stampURI
	d["seller_stamp"] = stampURI

	tplData := struct {
		DocNumber string
		Status    string
		D         map[string]interface{}
	}{
		DocNumber: docNumber,
		Status:    status,
		D:         d,
	}

	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, tplData); err != nil {
		return nil, fmt.Errorf("template execution failed for Certificate of Conformity: %w", err)
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var pdfBuffer []byte
	htmlContent := htmlBuf.String()

	err = chromedp.Run(ctx,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(ctx)
		}),
		chromedp.WaitReady("body"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed for Certificate of Conformity: %w", err)
	}

	return pdfBuffer, nil
}

// GenerateNonAsbestosDeclarationPDFWithChrome renders the Non-Asbestos Declaration HTML template
// and uses a headless Chrome instance to convert it to a crisp vector A4 PDF.
func GenerateNonAsbestosDeclarationPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", "non_asbestos_declaration.html")
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", "non_asbestos_declaration.html")
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	d := make(map[string]interface{})
	for k, v := range data {
		d[k] = v
	}

	d["doc_number"] = docNumber
	d["status"] = status

	logoURI := imageToDataURI(strVal(d, "firm_logo_path"))
	if logoURI == "" {
		logoURI = imageToDataURI(strVal(d, "seller_logo"))
	}
	sigURI := imageToDataURI(strVal(d, "firm_signature_path"))
	if sigURI == "" {
		sigURI = imageToDataURI(strVal(d, "seller_signature"))
	}
	stampURI := imageToDataURI(strVal(d, "firm_stamp_path"))
	if stampURI == "" {
		stampURI = imageToDataURI(strVal(d, "seller_stamp"))
	}

	d["firm_logo_path"] = logoURI
	d["firm_signature_path"] = sigURI
	d["seller_signature"] = sigURI
	d["firm_stamp_path"] = stampURI
	d["seller_stamp"] = stampURI

	d["prohibited_minerals"] = normalizeMapSliceKeys(d["prohibited_minerals"], map[string]string{
		"name": "Name", "common": "Common", "cas_number": "CasNumber", "status": "Status",
	})
	d["containers"] = normalizeMapSliceKeys(d["containers"], map[string]string{
		"index": "Index", "container_number": "ContainerNumber", "seal_number": "SealNumber",
		"container_type": "ContainerType", "package_count": "PackageCount", "package_type": "PackageType",
	})

	tplData := struct {
		DocNumber string
		Status    string
		D         map[string]interface{}
	}{
		DocNumber: docNumber,
		Status:    status,
		D:         d,
	}

	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, tplData); err != nil {
		return nil, fmt.Errorf("template execution failed for Non-Asbestos Declaration: %w", err)
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var pdfBuffer []byte
	htmlContent := htmlBuf.String()

	err = chromedp.Run(ctx,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(ctx)
		}),
		chromedp.WaitReady("body"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed for Non-Asbestos Declaration: %w", err)
	}

	return pdfBuffer, nil
}

func normalizeMapSliceKeys(raw interface{}, keyMap map[string]string) interface{} {
	items, ok := raw.([]interface{})
	if !ok {
		return raw
	}
	out := make([]map[string]interface{}, 0, len(items))
	for _, it := range items {
		m, ok := it.(map[string]interface{})
		if !ok {
			continue
		}
		norm := make(map[string]interface{}, len(m)+len(keyMap))
		for k, v := range m {
			norm[k] = v
		}
		for lowerKey, pascalKey := range keyMap {
			if norm[pascalKey] == nil && norm[lowerKey] != nil {
				norm[pascalKey] = norm[lowerKey]
			}
		}
		out = append(out, norm)
	}
	return out
}

// renderHTMLTemplateToChromePDF renders an A4 portrait HTML template cleanly via headless Chrome using
// NoSandbox/DisableGPU server-safe flags and inlined base64 firm logos, signatures, and stamps.
func renderHTMLTemplateToChromePDF(templateFile, docNumber, status string, data map[string]interface{}) ([]byte, error) {
	_, b, _, _ := runtime.Caller(0)
	tmplPath := filepath.Join(filepath.Dir(b), "..", "templates", templateFile)
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		tmplPath = filepath.Join("..", "templates", templateFile)
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return nil, err
	}

	d := make(map[string]interface{}, len(data)+8)
	for k, v := range data {
		d[k] = v
	}
	d["doc_number"] = docNumber
	d["status"] = status

	logoURI := imageToDataURI(strVal(d, "firm_logo_path"))
	if logoURI == "" {
		logoURI = imageToDataURI(strVal(d, "seller_logo"))
	}
	sigURI := imageToDataURI(strVal(d, "firm_signature_path"))
	if sigURI == "" {
		sigURI = imageToDataURI(strVal(d, "seller_signature"))
	}
	stampURI := imageToDataURI(strVal(d, "firm_stamp_path"))
	if stampURI == "" {
		stampURI = imageToDataURI(strVal(d, "seller_stamp"))
	}
	d["firm_logo_path"] = logoURI
	d["firm_signature_path"] = sigURI
	d["seller_signature"] = sigURI
	d["firm_stamp_path"] = stampURI
	d["seller_stamp"] = stampURI

	tplData := struct {
		DocNumber string
		Status    string
		D         map[string]interface{}
	}{
		DocNumber: docNumber,
		Status:    status,
		D:         d,
	}

	var htmlBuf bytes.Buffer
	if err := tmpl.Execute(&htmlBuf, tplData); err != nil {
		return nil, fmt.Errorf("template execution failed for %s: %w", templateFile, err)
	}

	chromeCtx, cancelChrome := createChromeContext()
	defer cancelChrome()

	ctx, cancel := context.WithTimeout(chromeCtx, 30*time.Second)
	defer cancel()

	var pdfBuffer []byte
	htmlContent := htmlBuf.String()
	err = chromedp.Run(ctx,
		chromedp.Navigate("about:blank"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, htmlContent).Do(ctx)
		}),
		chromedp.WaitReady("body"),
		chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithPaperWidth(8.27).
				WithPaperHeight(11.69).
				WithMarginTop(0).
				WithMarginBottom(0).
				WithMarginLeft(0).
				WithMarginRight(0).
				Do(ctx)
			if err != nil {
				return err
			}
			pdfBuffer = buf
			return nil
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("Chrome PDF rendering failed for %s: %w", templateFile, err)
	}
	return pdfBuffer, nil
}

// GenerateWarehouseReleasePDFWithChrome renders the EXW Warehouse Release Note A4 PDF via headless Chrome.
func GenerateWarehouseReleasePDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	return renderHTMLTemplateToChromePDF("warehouse_release.html", docNumber, status, data)
}

// GenerateShippingAdvicePDFWithChrome renders the CFR/CPT Notice of Shipment A4 PDF via headless Chrome.
func GenerateShippingAdvicePDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	return renderHTMLTemplateToChromePDF("shipping_advice.html", docNumber, status, data)
}

// GenerateRexStatementPDFWithChrome renders the EU REX Statement on Origin A4 PDF via headless Chrome.
func GenerateRexStatementPDFWithChrome(docNumber, status string, data map[string]interface{}) ([]byte, error) {
	return renderHTMLTemplateToChromePDF("rex_statement.html", docNumber, status, data)
}
