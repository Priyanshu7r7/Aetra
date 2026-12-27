package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSimplyDutyProvider_ParsesDutyVATMinimisAndNormalizesGB(t *testing.T) {
	var gotAPIKey, gotReqID, gotAccept, gotContentType string
	var gotBody simplyDutyGetDutyReq

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/duty/getduty" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		gotAPIKey = r.Header.Get("x-api-key")
		gotReqID = r.Header.Get("x-request-id")
		gotAccept = r.Header.Get("Accept")
		gotContentType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"DutyRate": 5.5,
			"VatRate": 10,
			"DutyMinimis": 10000,
			"VatMinimis": 10000,
			"HsCode": "1006.30.0000",
			"DutyType": "MFN"
		}`))
	}))
	defer srv.Close()

	p := newSimplyDutyProvider(srv.URL, "test-single-key", srv.Client())
	q, ok := p.Lookup("UK", "JP", "10063090")
	if !ok {
		t.Fatal("expected SimplyDuty lookup to succeed")
	}

	if gotAPIKey != "test-single-key" {
		t.Fatalf("expected x-api-key header, got %q", gotAPIKey)
	}
	if len(gotReqID) < 32 || !strings.Contains(gotReqID, "-") {
		t.Fatalf("expected UUIDv4 x-request-id header, got %q", gotReqID)
	}
	if gotAccept != "application/json" || gotContentType != "application/json" {
		t.Fatalf("unexpected headers accept=%q content-type=%q", gotAccept, gotContentType)
	}
	if gotBody.OriginCountryCode != "GB" || gotBody.DestinationCountryCode != "JP" || gotBody.HSCode != "1006.30" {
		t.Fatalf("unexpected request payload: %+v", gotBody)
	}

	if q.Source != TariffSourceSimplyDuty || q.SourceLabel != "SimplyDuty API" {
		t.Fatalf("unexpected source: %+v", q)
	}
	if q.MFNRate == nil || *q.MFNRate != 5.5 || q.DutyKind != DutyKindAdValorem || q.RawMFNText != "5.50%" {
		t.Fatalf("unexpected MFN rate: %+v", q)
	}
	if q.VATRate == nil || *q.VATRate != 10.0 || q.VATSource != TariffSourceSimplyDuty {
		t.Fatalf("unexpected VAT rate: %+v", q)
	}
	if q.NationalCode != "1006.30.0000" {
		t.Fatalf("unexpected HsCode: %q", q.NationalCode)
	}
	notes := strings.Join(q.Footnotes, " | ")
	if !strings.Contains(notes, "MFN") || !strings.Contains(notes, "Duty de minimis threshold: 10000") || !strings.Contains(notes, "VAT/GST de minimis threshold: 10000") {
		t.Fatalf("expected rate basis and de minimis footnotes, got %q", notes)
	}

	// Commercial fallback must NOT masquerade as authoritative government data.
	if isAuthoritativeTariffSource(TariffSourceSimplyDuty) {
		t.Fatal("SimplyDuty must not be classified as an authoritative government tariff source")
	}
	if canComputeAuthoritativeDutySaved(q) {
		t.Fatal("SimplyDuty quote must not enable authoritative DutySaved math")
	}
}

func TestSimplyDutyProvider_FreeDutyAndBackoffOn401And429(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusTooManyRequests} {
		var hits int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&hits, 1)
			w.WriteHeader(code)
		}))

		p := newSimplyDutyProvider(srv.URL, "test-key", srv.Client())
		if _, ok := p.Lookup("IN", "AE", "100630"); ok {
			srv.Close()
			t.Fatalf("expected HTTP %d lookup to fail", code)
		}
		if _, ok := p.Lookup("IN", "AE", "100630"); ok {
			srv.Close()
			t.Fatalf("expected second lookup during backoff to fail")
		}
		srv.Close()

		if got := atomic.LoadInt32(&hits); got != 1 {
			t.Fatalf("HTTP %d: expected circuit-breaker to stop second call (hits=%d, want 1)", code, got)
		}
	}

	// Verify 0% DutyRate maps cleanly to DutyKindFree
	freeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"DutyRate": 0, "VatRate": 5, "HsCode": 100630}`))
	}))
	defer freeSrv.Close()
	p := newSimplyDutyProvider(freeSrv.URL, "test-key", freeSrv.Client())
	q, ok := p.Lookup("IN", "AE", "100630")
	if !ok || q.DutyKind != DutyKindFree || q.RawMFNText != "Free" || q.MFNRate == nil || *q.MFNRate != 0 {
		t.Fatalf("expected DutyKindFree for 0%% rate, got %+v", q)
	}
	if q.NationalCode != "100630" {
		t.Fatalf("expected numeric HsCode stringified, got %q", q.NationalCode)
	}
}

func TestSimplyDutyProvider_ParsesLiveNestedGetDutySchema(t *testing.T) {
	liveJSON := []byte(`{"HSCode":"1006.30","duty":{"DutyRate":"0.00","DutyType":"General WTO","DutyHSCode":"1006.30.0000"}}`)
	q, ok := parseSimplyDutyResp(liveJSON)
	if !ok {
		t.Fatal("expected live nested SimplyDuty response to parse")
	}
	if q.Source != TariffSourceSimplyDuty || q.MFNRate == nil || *q.MFNRate != 0 || q.DutyKind != DutyKindFree {
		t.Fatalf("expected 0%% free ad-valorem rate from live nested payload, got %+v", q)
	}
	if q.NationalCode != "1006.30.0000" {
		t.Fatalf("expected DutyHSCode 1006.30.0000, got %q", q.NationalCode)
	}
	if !strings.Contains(strings.Join(q.Footnotes, " "), "General WTO") {
		t.Fatalf("expected DutyType footnote, got %v", q.Footnotes)
	}
	if q.VATRate != nil {
		t.Fatalf("expected nil VATRate when /duty/getduty omits VAT, got %v", *q.VATRate)
	}
}

func TestTariffWaterfall_SimplyDutySkippedForFreeLiveCorridorsAndUsedBeforeWITS(t *testing.T) {
	var sdHits int32
	sdSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&sdHits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"DutyRate": 5, "VatRate": 5, "HsCode": "1006.30.00"}`))
	}))
	defer sdSrv.Close()

	ukSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/headings/6109":
			_, _ = w.Write([]byte(`{
				"data": {"id":"1","type":"heading","attributes":{"goods_nomenclature_item_id":"6109000000"}},
				"included": [
					{"id":"10","type":"commodity","attributes":{"goods_nomenclature_item_id":"6109100010","declarable":true,"validity_end_date":null}}
				]
			}`))
		case "/commodities/6109100010":
			_, _ = w.Write([]byte(`{
				"data": {"id":"1","type":"commodity","attributes":{"goods_nomenclature_item_id":"6109100010","declarable":true}},
				"included": [
					{"id":"103","type":"measure_type","attributes":{"description":"Third country duty","measure_type_series_id":"C"}},
					{"id":"de-mfn","type":"duty_expression","attributes":{"base":"12.00 %","verbose_duty":"12.00%"}},
					{"id":"m1","type":"measure","attributes":{"import":true,"vat":false,"excise":false},"relationships":{"measure_type":{"data":{"id":"103","type":"measure_type"}},"duty_expression":{"data":{"id":"de-mfn","type":"duty_expression"}}}}
				]
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ukSrv.Close()

	usSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"htsno":"6109.10.00","general":"16.5%","special":"Free (AU)","other":"90%","footnotes":[]}]`))
	}))
	defer usSrv.Close()

	caSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"d":{"results":[{"TariffNumber":"6109.10.00.11","GSTIndicator":true,"to_customsDuties":{"results":[{"TariffTreatmentCode":"002","AdValoremRateRegValue":"18.00000"}]}}]}}`))
	}))
	defer caSrv.Close()

	var witsHits int32
	wf := &TariffWaterfall{
		uk:         newUKTradeTariffProvider(ukSrv.URL, ukSrv.Client()),
		us:         newUSITCTariffProvider(usSrv.URL, usSrv.Client()),
		ca:         newCACBSATariffProvider(caSrv.URL, caSrv.Client()),
		simplyDuty: newSimplyDutyProvider(sdSrv.URL, "sd-test-key", sdSrv.Client()),
		witsLookup: func(reporter, partner, hsCode string) (WITSTariffResult, error) {
			atomic.AddInt32(&witsHits, 1)
			return WITSTariffResult{Rate: 7.5, Year: 2024, Source: TariffSourceWITSLive}, nil
		},
	}

	// 1. GB, US, CA must hit free live national APIs and NEVER spend SimplyDuty credits.
	if q := wf.Resolve("IN", "GB", "610910"); q.Source != TariffSourceUKLive {
		t.Fatalf("expected UK live, got %+v", q)
	}
	if q := wf.Resolve("IN", "US", "610910"); q.Source != TariffSourceUSLive {
		t.Fatalf("expected US live, got %+v", q)
	}
	if q := wf.Resolve("IN", "CA", "610910"); q.Source != TariffSourceCALive {
		t.Fatalf("expected CA live, got %+v", q)
	}
	// EU27 must also never spend SimplyDuty credits even if local EU DB is absent (falls back to WITS).
	if q := wf.Resolve("IN", "DE", "610910"); q.Source != TariffSourceWITSLive {
		t.Fatalf("expected EU27 fallback to WITS without calling SimplyDuty, got %+v", q)
	}
	if got := atomic.LoadInt32(&sdHits); got != 0 {
		t.Fatalf("expected 0 SimplyDuty calls for GB/US/CA/EU27, got %d", got)
	}

	// 2. Non-free-API corridor (IN -> AE) hits SimplyDuty BEFORE WITS when configured.
	witsBefore := atomic.LoadInt32(&witsHits)
	qAE := wf.Resolve("IN", "AE", "100630")
	if qAE.Source != TariffSourceSimplyDuty || qAE.VATRate == nil || *qAE.VATRate != 5.0 {
		t.Fatalf("expected SimplyDuty hit for IN->AE, got %+v", qAE)
	}
	if atomic.LoadInt32(&sdHits) != 1 {
		t.Fatalf("expected 1 SimplyDuty call for IN->AE, got %d", sdHits)
	}
	if atomic.LoadInt32(&witsHits) != witsBefore {
		t.Fatal("expected WITS not called when SimplyDuty succeeds")
	}

	// 3. When SimplyDuty is unconfigured, IN -> JP falls back cleanly to WITS.
	wfNoSD := &TariffWaterfall{
		simplyDuty: newSimplyDutyProvider(sdSrv.URL, "", sdSrv.Client()),
		witsLookup: wf.witsLookup,
	}
	if qJP := wfNoSD.Resolve("IN", "JP", "100630"); qJP.Source != TariffSourceWITSLive || qJP.MFNRate == nil || *qJP.MFNRate != 7.5 {
		t.Fatalf("expected WITS fallback when SimplyDuty unconfigured, got %+v", qJP)
	}
}
