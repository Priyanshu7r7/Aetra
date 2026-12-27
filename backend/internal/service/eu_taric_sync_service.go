package service

import (
	"archive/zip"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

const (
	euTaricReleasesAPI     = "https://api.github.com/repos/rousseauxy/taric-opendata/releases?per_page=15"
	euTaricFallbackBaseURL = "https://github.com/rousseauxy/taric-opendata/releases/download/fr-2026-12/RITA_NomencDroit.zip"
	euTaricMinHealthyLines = 8000
	euTaricBatchSize       = 500
	euTaricAdvisoryLockID  = int64(80402026)
)

var reFRTag = regexp.MustCompile(`^fr-\d{4}-\d{2}$`)

type ritaTable struct {
	Caracteristiques struct {
		DateMaj string `xml:"dateMaj"`
	} `xml:"caracteristiques"`
	Lignes []ritaLigne `xml:"contenu>ligne"`
}

type ritaLigne struct {
	Code        string          `xml:"code"`
	Statut      string          `xml:"statut"`
	Description string          `xml:"description"`
	Mesures     []ritaMesureTec `xml:"mesuresTec>mesureTec"`
}

type ritaMesureTec struct {
	CodGeo      string      `xml:"codGeo"`
	DatFin      string      `xml:"datFin"`
	DroitDouane *ritaTariff `xml:"droitDouane"`
	TaxeTva     *ritaTariff `xml:"taxeTva"`
}

type ritaTariff struct {
	CodMesa string `xml:"codMesa"`
	Unite   string `xml:"unite"`
	Taux    string `xml:"taux"`
}

// EUTaricSyncService safely downloads, stages, validates, and version-merges official
// EU 10-digit TARIC duties (via daily-updated RITA_NomencDroit.zip) into PostgreSQL.
// Old rates are NEVER deleted — changed rows receive valid_to = yesterday for auditability.
type EUTaricSyncService struct {
	db         *gorm.DB
	httpClient *http.Client
	notifier   *NotificationService
	mu         sync.Mutex
	running    bool
}

func NewEUTaricSyncService(db *gorm.DB) *EUTaricSyncService {
	return &EUTaricSyncService{
		db:         db,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
}

// SetNotifier wires optional in-app/email alerts so failed or stale monthly EU syncs
// notify super_admin / firm owners instead of failing silently in server logs.
func (s *EUTaricSyncService) SetNotifier(n *NotificationService) {
	if s != nil {
		s.notifier = n
	}
}

func (s *EUTaricSyncService) notifyAdmins(title, message, severity string) {
	if s == nil || s.notifier == nil || s.db == nil {
		return
	}
	if !s.db.Migrator().HasTable(&models.User{}) || !s.db.Migrator().HasTable(&models.Notification{}) {
		return
	}
	var admins []models.User
	if err := s.db.Where("role IN ?", []string{"super_admin", "firm_owner"}).Limit(20).Find(&admins).Error; err != nil {
		return
	}
	for _, u := range admins {
		firmID := u.ID
		if u.FirmID != nil && *u.FirmID > 0 {
			firmID = *u.FirmID
		}
		// Deduplicate per admin+title within 24h so retries never spam the bell icon.
		var count int64
		since := time.Now().Add(-24 * time.Hour)
		s.db.Model(&models.Notification{}).
			Where("user_id = ? AND type = ? AND created_at >= ?", u.ID, "eu_taric_sync_alert", since).
			Count(&count)
		if count > 0 {
			continue
		}
		_ = s.notifier.CreateNotification(&models.Notification{
			UserID:   u.ID,
			FirmID:   firmID,
			Type:     "eu_taric_sync_alert",
			Title:    title,
			Message:  message,
			Severity: severity,
		}, 0)
	}
}

// StartBackgroundScheduler checks on startup if eu_taric_lines is empty or >30 days old,
// warms it safely off the main thread, and schedules monthly refresh checks every 24h.
func (s *EUTaricSyncService) StartBackgroundScheduler() {
	if s == nil || s.db == nil {
		return
	}
	go func() {
		// Let HTTP server bind first
		time.Sleep(3 * time.Second)
		if s.needsSync() {
			if _, err := s.SyncLatest(); err != nil {
				log.Printf("[EUTaricSync] initial background sync failed (keeping existing rows): %v", err)
			}
		}
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			if s.needsSync() {
				if _, err := s.SyncLatest(); err != nil {
					log.Printf("[EUTaricSync] scheduled sync failed (keeping existing rows): %v", err)
				}
			}
		}
	}()
}

func (s *EUTaricSyncService) needsSync() bool {
	if !s.db.Migrator().HasTable(&models.EUTaricLine{}) {
		return false
	}
	var count int64
	if err := s.db.Model(&models.EUTaricLine{}).Where("valid_to IS NULL").Count(&count).Error; err != nil {
		return false
	}
	if count < euTaricMinHealthyLines {
		return true
	}
	var last models.EUTaricSyncRun
	if err := s.db.Where("status = ?", "completed").Order("finished_at DESC, id DESC").First(&last).Error; err != nil {
		return true
	}
	if last.FinishedAt == nil {
		return true
	}
	return time.Since(*last.FinishedAt) > 28*24*time.Hour
}

// resolveLatestFRReleaseURL finds the newest fr-YYYY-MM release containing RITA_NomencDroit.zip.
func (s *EUTaricSyncService) resolveLatestFRReleaseURL() (downloadURL, tagName string) {
	req, err := http.NewRequest(http.MethodGet, euTaricReleasesAPI, nil)
	if err != nil {
		return euTaricFallbackBaseURL, "fr-2026-12"
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Revoxim-Tariff-Sync/1.0")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return euTaricFallbackBaseURL, "fr-2026-12"
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return euTaricFallbackBaseURL, "fr-2026-12"
	}
	var releases []struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&releases); err != nil {
		return euTaricFallbackBaseURL, "fr-2026-12"
	}
	for _, rel := range releases {
		if !reFRTag.MatchString(rel.TagName) {
			continue
		}
		for _, a := range rel.Assets {
			if a.Name == "RITA_NomencDroit.zip" && a.BrowserDownloadURL != "" {
				return a.BrowserDownloadURL, rel.TagName
			}
		}
	}
	return euTaricFallbackBaseURL, "fr-2026-12"
}

// SyncLatest downloads the latest official EU/FR TARIC ZIP to disk and performs a
// crash-safe staging + versioned merge.
func (s *EUTaricSyncService) SyncLatest() (*models.EUTaricSyncRun, error) {
	dlURL, tag := s.resolveLatestFRReleaseURL()
	return s.SyncFromURL(dlURL, tag)
}

// SyncFromURL streams a RITA_NomencDroit.zip archive from dlURL into a temporary file,
// validates the parsed row count, and merges into eu_taric_lines inside one transaction.
func (s *EUTaricSyncService) SyncFromURL(dlURL, sourceTag string) (*models.EUTaricSyncRun, error) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil, fmt.Errorf("EU TARIC sync already running")
	}
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	// Distributed PostgreSQL advisory lock prevents two containers from racing on eu_taric_staging.
	if s.db != nil && s.db.Dialector.Name() == "postgres" {
		var locked bool
		if err := s.db.Raw("SELECT pg_try_advisory_lock(?)", euTaricAdvisoryLockID).Scan(&locked).Error; err == nil {
			if !locked {
				return nil, fmt.Errorf("EU TARIC sync already locked by another server instance")
			}
			defer func() {
				_ = s.db.Exec("SELECT pg_advisory_unlock(?)", euTaricAdvisoryLockID).Error
			}()
		}
	}

	// Mark orphaned "running" records (>30m old from crashed processes) as failed.
	if s.db != nil && s.db.Migrator().HasTable(&models.EUTaricSyncRun{}) {
		cutoff := time.Now().UTC().Add(-30 * time.Minute)
		now := time.Now().UTC()
		_ = s.db.Model(&models.EUTaricSyncRun{}).
			Where("status = ? AND started_at < ?", "running", cutoff).
			Updates(map[string]any{"status": "failed", "error_message": "interrupted before completion", "finished_at": now}).Error
	}

	run := &models.EUTaricSyncRun{
		SourceTag: sourceTag,
		Status:    "running",
		StartedAt: time.Now().UTC(),
	}
	if s.db.Migrator().HasTable(&models.EUTaricSyncRun{}) {
		_ = s.db.Create(run).Error
	}

	fail := func(err error) (*models.EUTaricSyncRun, error) {
		now := time.Now().UTC()
		run.Status = "failed"
		run.ErrorMessage = err.Error()
		run.FinishedAt = &now
		if run.ID > 0 {
			_ = s.db.Save(run).Error
		}
		s.notifyAdmins(
			"EU TARIC Sync Failed",
			fmt.Sprintf("Monthly EU 10-digit tariff sync (%s) failed: %s. Existing active rates remain safely untouched.", sourceTag, err.Error()),
			"warning",
		)
		return run, err
	}

	// 1. Stream ZIP directly to temp file (never loads full archive into RAM)
	tmpFile, err := os.CreateTemp("", "eu-taric-*.zip")
	if err != nil {
		return fail(fmt.Errorf("create temp zip: %w", err))
	}
	tmpPath := tmpFile.Name()
	defer func() {
		tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	req, err := http.NewRequest(http.MethodGet, dlURL, nil)
	if err != nil {
		return fail(err)
	}
	req.Header.Set("User-Agent", "Revoxim-Tariff-Sync/1.0")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fail(fmt.Errorf("download %s: %w", dlURL, err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fail(fmt.Errorf("download HTTP %d from %s", resp.StatusCode, dlURL))
	}
	if _, err := io.Copy(tmpFile, io.LimitReader(resp.Body, 50<<20)); err != nil {
		return fail(fmt.Errorf("stream zip to disk: %w", err))
	}
	if err := tmpFile.Close(); err != nil {
		return fail(err)
	}

	inserted, retired, staged, srcDate, err := s.ImportZipFile(tmpPath, sourceTag, euTaricMinHealthyLines)
	if err != nil {
		return fail(err)
	}
	now := time.Now().UTC()
	run.SourceDate = srcDate
	run.StagedRows = staged
	run.InsertedRows = inserted
	run.RetiredRows = retired
	run.Status = "completed"
	run.FinishedAt = &now
	if run.ID > 0 {
		_ = s.db.Save(run).Error
	}
	log.Printf("[EUTaricSync] Completed %s (date=%s): staged=%d inserted=%d retired=%d", sourceTag, srcDate, staged, inserted, retired)
	return run, nil
}

// ImportZipFile parses a local RITA_NomencDroit.zip archive sequentially into eu_taric_staging,
// checks minUniqueCodes for corruption protection, and performs a versioned transactional merge.
func (s *EUTaricSyncService) ImportZipFile(zipPath, sourceTag string, minUniqueCodes int) (inserted, retired, staged int, sourceDate string, err error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, 0, 0, "", fmt.Errorf("open zip: %w", err)
	}
	defer zr.Close()

	// Clear staging before filling
	if err := s.db.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.EUTaricStaging{}).Error; err != nil {
		return 0, 0, 0, "", fmt.Errorf("clear staging: %w", err)
	}

	seenKeys := make(map[string]bool, 18000)
	uniqueCodes := make(map[string]bool, 18000)
	batch := make([]models.EUTaricStaging, 0, euTaricBatchSize)

	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := s.db.CreateInBatches(batch, euTaricBatchSize).Error; err != nil {
			return err
		}
		staged += len(batch)
		batch = batch[:0]
		return nil
	}

	for _, f := range zr.File {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			_ = s.db.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.EUTaricStaging{}).Error
			return 0, 0, staged, sourceDate, fmt.Errorf("open zip entry %s: %w", f.Name, err)
		}
		data, err := io.ReadAll(io.LimitReader(rc, 20<<20))
		rc.Close()
		if err != nil {
			_ = s.db.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.EUTaricStaging{}).Error
			return 0, 0, staged, sourceDate, fmt.Errorf("read zip entry %s: %w", f.Name, err)
		}
		var tbl ritaTable
		if err := xml.Unmarshal(data, &tbl); err != nil {
			_ = s.db.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.EUTaricStaging{}).Error
			return 0, 0, staged, sourceDate, fmt.Errorf("parse XML entry %s: %w", f.Name, err)
		}
		if sourceDate == "" && strings.TrimSpace(tbl.Caracteristiques.DateMaj) != "" {
			sourceDate = strings.TrimSpace(tbl.Caracteristiques.DateMaj)
		}

		for _, ligne := range tbl.Lignes {
			code := strings.TrimSpace(ligne.Code)
			if len(code) != 10 {
				continue
			}
			desc := strings.ReplaceAll(strings.TrimSpace(ligne.Description), "|", " ")
			if runes := []rune(desc); len(runes) > 280 {
				desc = string(runes[:280])
			}
			for _, m := range ligne.Mesures {
				// Skip explicitly expired measures
				if strings.TrimSpace(m.DatFin) != "" {
					if endDt, pErr := time.Parse("02/01/2006", strings.TrimSpace(m.DatFin)); pErr == nil && endDt.Before(time.Now().Truncate(24*time.Hour)) {
						continue
					}
				}
				if m.DroitDouane == nil {
					continue
				}
				geo := strings.ToUpper(strings.TrimSpace(m.CodGeo))
				if geo == "" {
					geo = "1011"
				}
				dutyExpr, dutyRate, dutyKind := parseRITADuty(m.DroitDouane)
				if dutyExpr == "" {
					continue
				}
				var frVat *float64
				if m.TaxeTva != nil && strings.TrimSpace(m.TaxeTva.Unite) == "%" {
					if v, pErr := strconv.ParseFloat(strings.TrimSpace(m.TaxeTva.Taux), 64); pErr == nil {
						frVat = &v
					}
				}
				measureType := "PREF"
				if geo == "1011" {
					measureType = "MFN"
				} else if geo == "RU" || geo == "BY" {
					measureType = "ADDITIONAL"
				}

				dedupeKey := code + "|" + geo
				if seenKeys[dedupeKey] {
					continue
				}
				seenKeys[dedupeKey] = true
				uniqueCodes[code] = true

				batch = append(batch, models.EUTaricStaging{
					TaricCode:       code,
					OriginGeo:       geo,
					MeasureType:     measureType,
					DutyExpr:        dutyExpr,
					DutyKind:        dutyKind,
					DutyRatePercent: dutyRate,
					FrVatPercent:    frVat,
					Description:     desc,
					SourceTag:       sourceTag,
				})
				if len(batch) >= euTaricBatchSize {
					if err := flush(); err != nil {
						_ = s.db.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.EUTaricStaging{}).Error
						return 0, 0, staged, sourceDate, fmt.Errorf("flush staging: %w", err)
					}
				}
			}
		}
	}
	if err := flush(); err != nil {
		return 0, 0, staged, sourceDate, fmt.Errorf("final flush staging: %w", err)
	}

	if minUniqueCodes > 0 && len(uniqueCodes) < minUniqueCodes {
		_ = s.db.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.EUTaricStaging{}).Error
		return 0, 0, staged, sourceDate, fmt.Errorf("sanity check failed: parsed only %d unique 10-digit EU TARIC codes (need >= %d) — keeping previous clean data", len(uniqueCodes), minUniqueCodes)
	}

	// Single-transaction versioned merge: NEVER deletes historical rows!
	today := time.Now().UTC().Truncate(24 * time.Hour)
	yesterday := today.AddDate(0, 0, -1)

	err = s.db.Transaction(func(tx *gorm.DB) error {
		var stagedRows []models.EUTaricStaging
		if err := tx.Find(&stagedRows).Error; err != nil {
			return err
		}
		var activeRows []models.EUTaricLine
		if err := tx.Where("valid_to IS NULL").Find(&activeRows).Error; err != nil {
			return err
		}

		activeByKey := make(map[string]models.EUTaricLine, len(activeRows))
		for _, a := range activeRows {
			activeByKey[a.TaricCode+"|"+a.OriginGeo] = a
		}
		stagedKeys := make(map[string]bool, len(stagedRows))
		toRetireIDs := make([]uint, 0)
		toInsert := make([]models.EUTaricLine, 0)

		toRetireSameDayIDs := make([]uint, 0)
		for _, st := range stagedRows {
			k := st.TaricCode + "|" + st.OriginGeo
			stagedKeys[k] = true
			if cur, exists := activeByKey[k]; exists {
				sameDuty := cur.DutyExpr == st.DutyExpr && cur.DutyKind == st.DutyKind && cur.MeasureType == st.MeasureType
				sameVat := (cur.FrVatPercent == nil && st.FrVatPercent == nil) ||
					(cur.FrVatPercent != nil && st.FrVatPercent != nil && *cur.FrVatPercent == *st.FrVatPercent)
				if sameDuty && sameVat {
					continue // unchanged — keep active row untouched
				}
				if cur.ValidFrom.UTC().Truncate(24*time.Hour).Equal(today) {
					toRetireSameDayIDs = append(toRetireSameDayIDs, cur.ID)
				} else {
					toRetireIDs = append(toRetireIDs, cur.ID)
				}
			}
			toInsert = append(toInsert, models.EUTaricLine{
				TaricCode:       st.TaricCode,
				OriginGeo:       st.OriginGeo,
				MeasureType:     st.MeasureType,
				DutyExpr:        st.DutyExpr,
				DutyKind:        st.DutyKind,
				DutyRatePercent: st.DutyRatePercent,
				FrVatPercent:    st.FrVatPercent,
				Description:     st.Description,
				SourceTag:       st.SourceTag,
				ValidFrom:       today,
				ValidTo:         nil,
			})
		}

		// Retire active rows that disappeared from the latest schedule
		for k, cur := range activeByKey {
			if !stagedKeys[k] {
				if cur.ValidFrom.UTC().Truncate(24*time.Hour).Equal(today) {
					toRetireSameDayIDs = append(toRetireSameDayIDs, cur.ID)
				} else {
					toRetireIDs = append(toRetireIDs, cur.ID)
				}
			}
		}

		for i := 0; i < len(toRetireIDs); i += 1000 {
			end := i + 1000
			if end > len(toRetireIDs) {
				end = len(toRetireIDs)
			}
			if err := tx.Model(&models.EUTaricLine{}).Where("id IN ?", toRetireIDs[i:end]).Update("valid_to", yesterday).Error; err != nil {
				return err
			}
		}
		for i := 0; i < len(toRetireSameDayIDs); i += 1000 {
			end := i + 1000
			if end > len(toRetireSameDayIDs) {
				end = len(toRetireSameDayIDs)
			}
			if err := tx.Model(&models.EUTaricLine{}).Where("id IN ?", toRetireSameDayIDs[i:end]).Update("valid_to", today).Error; err != nil {
				return err
			}
		}
		retired = len(toRetireIDs) + len(toRetireSameDayIDs)

		if len(toInsert) > 0 {
			if err := tx.CreateInBatches(toInsert, euTaricBatchSize).Error; err != nil {
				return err
			}
		}
		inserted = len(toInsert)

		// Clean disposable staging table
		return tx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.EUTaricStaging{}).Error
	})
	if err != nil {
		return 0, 0, staged, sourceDate, fmt.Errorf("versioned merge transaction failed: %w", err)
	}
	return inserted, retired, staged, sourceDate, nil
}

func parseRITADuty(dd *ritaTariff) (expr string, rate *float64, kind string) {
	if dd == nil {
		return "", nil, DutyKindUnknown
	}
	unit := strings.ToUpper(strings.TrimSpace(dd.Unite))
	rawVal := strings.TrimSpace(dd.Taux)
	mesa := strings.ToUpper(strings.TrimSpace(dd.CodMesa))
	if rawVal == "" {
		return "", nil, DutyKindUnknown
	}
	val, err := strconv.ParseFloat(strings.ReplaceAll(rawVal, ",", "."), 64)
	if err != nil {
		return rawVal, nil, DutyKindUnknown
	}
	if unit == "%" {
		if val == 0 {
			z := 0.0
			return "Free", &z, DutyKindFree
		}
		v := val
		return formatPercentRaw(v), &v, DutyKindAdValorem
	}
	// Specific duty (e.g., EUR 175 / TNE) — preserve verbatim with nil numeric rate!
	if unit == "" {
		unit = "EUR"
	}
	if mesa != "" {
		return fmt.Sprintf("%s %.4g / %s", unit, val, mesa), nil, DutyKindSpecific
	}
	return fmt.Sprintf("%s %.4g", unit, val), nil, DutyKindSpecific
}
