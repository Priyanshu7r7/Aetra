package governance

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"exim-backend/internal/billing"
	"exim-backend/internal/models"

	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func loadEnvMap(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return out
}

// openIsolatedPGSchema creates a throwaway Postgres schema inside the configured test DB,
// migrates only billing + governance tables with production partial unique indexes, and
// unconditionally drops the schema on t.Cleanup so live data is never touched.
func openIsolatedPGSchema(t *testing.T) *gorm.DB {
	t.Helper()
	env := loadEnvMap("../../.env")
	get := func(k, fallback string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		if v := env[k]; v != "" {
			return v
		}
		return fallback
	}
	host := get("DB_HOST", "localhost")
	port := get("DB_PORT", "5432")
	user := get("DB_USER", "yakuza")
	dbname := get("DB_NAME", "exim")
	pass := get("DB_PASSWORD", "")

	baseDSN := fmt.Sprintf("host=%s port=%s user=%s dbname=%s password=%s sslmode=disable", host, port, user, dbname, pass)
	adminDB, err := gorm.Open(postgres.Open(baseDSN), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Skipf("postgres unavailable for Phase 5 real-lock concurrency tests: %v", err)
	}
	sqlAdmin, err := adminDB.DB()
	if err != nil || sqlAdmin.Ping() != nil {
		t.Skipf("postgres ping failed for Phase 5 concurrency tests")
	}

	schema := fmt.Sprintf("phase5_test_%d", time.Now().UnixNano())
	if err := adminDB.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatalf("create isolated schema %s: %v", schema, err)
	}
	t.Cleanup(func() {
		_ = adminDB.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE").Error
		_ = sqlAdmin.Close()
	})

	scopedDSN := baseDSN + " search_path=" + schema
	db, err := gorm.Open(postgres.Open(scopedDSN), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open scoped postgres schema: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql.DB: %v", err)
	}
	sqlDB.SetMaxOpenConns(20)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(
		&models.User{},
		&models.FirmProfile{},
		&models.Plan{},
		&models.FirmSubscription{},
		&models.TokenTransaction{},
		&models.AdminAuditEvent{},
		&models.GeneratedDocument{},
		&models.ApprovalRequest{},
		&models.ApprovalEvent{},
		&models.Notification{},
	); err != nil {
		t.Fatalf("automigrate isolated schema: %v", err)
	}
	// Production partial unique indexes that guarantee lock/idempotency integrity.
	stmts := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_token_tx_firm_reason_period ON token_transactions (firm_id, reason, period_key) WHERE period_key <> ''`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_approval_pending_entity ON approval_requests (firm_id, entity_type, entity_id, action) WHERE status = 'PENDING'`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_approval_idempotency ON approval_requests (idempotency_key) WHERE idempotency_key <> ''`,
	}
	for _, s := range stmts {
		if err := db.Exec(s).Error; err != nil {
			t.Fatalf("create index %s: %v", s, err)
		}
	}
	return db
}

// Race A: Real Postgres SELECT ... FOR UPDATE prevents 4/5 -> 6/5 concurrent seat overrun.
func TestPhase5PG_ConcurrentSeatLockRace(t *testing.T) {
	db := openIsolatedPGSchema(t)

	plan := models.Plan{Code: "team_5", Name: "Team 5", MaxSeats: 5, FeaturesJSON: datatypes.JSON([]byte(`{}`))}
	db.Create(&plan)
	owner := models.User{Name: "Owner", Email: "o@race.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	fid := owner.ID
	db.Create(&models.FirmSubscription{FirmID: fid, PlanID: plan.ID, Status: billing.StatusActive})

	// Seed 3 more users (total = 4/5 active seats).
	for i := 0; i < 3; i++ {
		db.Create(&models.User{Name: fmt.Sprintf("U%d", i), Email: fmt.Sprintf("u%d@race.com", i), PasswordHash: "x", Role: "employee", FirmID: &fid, CreatedByID: &fid})
	}

	const racers = 6
	start := make(chan struct{})
	var wins, seatErrs atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			err := billing.WithSeatLock(db, fid, func(tx *gorm.DB) error {
				return tx.Create(&models.User{
					Name: fmt.Sprintf("Racer%d", idx), Email: fmt.Sprintf("racer%d@race.com", idx),
					PasswordHash: "x", Role: "employee", FirmID: &fid, CreatedByID: &fid,
				}).Error
			})
			if err == nil {
				wins.Add(1)
			} else if errors.Is(err, billing.ErrSeatLimitReached) {
				seatErrs.Add(1)
			} else {
				t.Errorf("unexpected seat lock error: %v", err)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if wins.Load() != 1 || seatErrs.Load() != racers-1 {
		t.Fatalf("SEAT RACE FAILED: wins=%d seatErrs=%d (expected 1 win, %d ErrSeatLimitReached)", wins.Load(), seatErrs.Load(), racers-1)
	}
	finalSeats, err := billing.CountActiveSeats(db, fid)
	if err != nil || finalSeats != 5 {
		t.Fatalf("expected final active seats=5, got %d (err=%v)", finalSeats, err)
	}
}

// Race B: Real Postgres UNIQUE (firm_id, reason, period_key) prevents concurrent double monthly grant.
func TestPhase5PG_ConcurrentDoubleMonthlyGrant(t *testing.T) {
	db := openIsolatedPGSchema(t)

	owner := models.User{Name: "Owner", Email: "tok@race.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	fid := owner.ID
	db.Create(&models.FirmProfile{UserID: fid, ScreeningTokensBalance: 20})

	subSvc := billing.NewSubscriptionService(db, billing.NewResolver(db), nil)

	const racers = 10
	start := make(chan struct{})
	var wins, dups atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := subSvc.GrantMonthlyTokens(owner.ID, fid, 100, "2026-12", "monthly", "127.0.0.1")
			if err == nil {
				wins.Add(1)
			} else if errors.Is(err, billing.ErrDuplicateTokenGrant) {
				dups.Add(1)
			} else {
				t.Errorf("unexpected token grant error: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()

	if wins.Load() != 1 || dups.Load() != racers-1 {
		t.Fatalf("DOUBLE GRANT RACE FAILED: wins=%d dups=%d (expected 1 win, %d dup)", wins.Load(), dups.Load(), racers-1)
	}
	var fp models.FirmProfile
	db.Where("user_id = ?", fid).First(&fp)
	if fp.ScreeningTokensBalance != 120 {
		t.Fatalf("expected final token balance=120, got %d", fp.ScreeningTokensBalance)
	}
}

// Race C: Real Postgres FOR UPDATE prevents concurrent double-approve on the same pending request.
func TestPhase5PG_ConcurrentDoubleApproveRace(t *testing.T) {
	db := openIsolatedPGSchema(t)

	owner := models.User{Name: "Owner", Email: "appr@race.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	fid := owner.ID
	emp := models.User{Name: "Emp", Email: "eappr@race.com", PasswordHash: "x", Role: "employee", FirmID: &fid, CreatedByID: &fid}
	db.Create(&emp)
	doc := models.GeneratedDocument{ProductID: 1, DocType: "CommercialInvoice", Status: "draft", DocData: `{"total":1000}`, CreatedByUserID: &emp.ID}
	db.Create(&doc)

	eng := NewEngine(db)
	eng.SetApplyApprovedCallback(ApplyApprovedDomainEffect)
	req, err := eng.Submit(SubmitInput{
		FirmID: fid, EntityType: models.ApprovalEntityGeneratedDoc, EntityID: doc.ID, Action: "finalize",
		MakerUserID: emp.ID, MakerRole: "employee", PayloadSHA256: "abc123", SLAHours: 24,
	})
	if err != nil {
		t.Fatalf("submit approval: %v", err)
	}

	actor := ActorMeta{
		UserID: owner.ID, Role: "firm_owner", FirmID: fid,
		Caps: ResolveCapabilities("firm_owner", "general", nil),
	}

	const racers = 8
	start := make(chan struct{})
	var wins, already atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, dErr := eng.Decide(DecideInput{
				RequestID:       req.ID,
				Decision:        DecisionApprove,
				LivePayloadHash: "abc123",
				Actor:           actor,
			})
			if dErr == nil {
				wins.Add(1)
			} else if errors.Is(dErr, ErrNotPending) {
				already.Add(1)
			} else {
				t.Errorf("unexpected double-approve error: %v", dErr)
			}
		}()
	}
	close(start)
	wg.Wait()

	if wins.Load() != 1 || already.Load() != racers-1 {
		t.Fatalf("DOUBLE APPROVE RACE FAILED: wins=%d already=%d (expected 1 win, %d ErrNotPending)", wins.Load(), already.Load(), racers-1)
	}
	var approvedEvents int64
	db.Model(&models.ApprovalEvent{}).Where("request_id = ? AND event_type = 'APPROVED'", req.ID).Count(&approvedEvents)
	if approvedEvents != 1 {
		t.Fatalf("expected exactly 1 APPROVED audit event, got %d", approvedEvents)
	}
}

// Race D: Real Postgres FOR UPDATE SKIP LOCKED ensures multi-replica escalation sweeps
// never double-escalate or auto-approve overdue requests.
func TestPhase5PG_MultiReplicaSkipLockedEscalation(t *testing.T) {
	db := openIsolatedPGSchema(t)

	owner := models.User{Name: "Owner", Email: "esc@race.com", PasswordHash: "x", Role: "firm_owner"}
	db.Create(&owner)
	fid := owner.ID
	emp := models.User{Name: "Emp", Email: "eesc@race.com", PasswordHash: "x", Role: "employee", FirmID: &fid, CreatedByID: &fid}
	db.Create(&emp)

	now := time.Now().UTC()
	past := now.Add(-2 * time.Hour)
	for i := 1; i <= 3; i++ {
		db.Create(&models.ApprovalRequest{
			FirmID: fid, EntityType: models.ApprovalEntityGeneratedDoc, EntityID: uint(i), Action: "finalize",
			MakerUserID: emp.ID, Status: models.ApprovalStatusPending,
			SLADueAt: &past, NextEscalationAt: &past, EscalationLevel: 0,
			ProposedJSON: datatypes.JSON([]byte(`{}`)), TouchedByJSON: datatypes.JSON([]byte(`[]`)),
			DiffJSON: datatypes.JSON([]byte(`[]`)), PayloadSHA256: "h", Summary: fmt.Sprintf("Doc %d", i),
		})
	}

	const replicas = 4
	start := make(chan struct{})
	var totalEscalated atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < replicas; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := NewEscalationWorker(db, time.Minute)
			<-start
			n, err := w.RunOnce(now, 10)
			if err != nil {
				t.Errorf("escalation worker error: %v", err)
				return
			}
			totalEscalated.Add(int32(n))
		}()
	}
	close(start)
	wg.Wait()

	if totalEscalated.Load() != 3 {
		t.Fatalf("SKIP LOCKED FAILED: expected total escalated=3 across %d replicas, got %d", replicas, totalEscalated.Load())
	}
	var reqs []models.ApprovalRequest
	db.Find(&reqs)
	for _, r := range reqs {
		if r.Status != models.ApprovalStatusPending {
			t.Fatalf("escalation worker MUST NEVER auto-approve: req %d status=%s", r.ID, r.Status)
		}
		if r.EscalationLevel != 1 {
			t.Fatalf("expected req %d escalation_level=1 (no double escalation), got %d", r.ID, r.EscalationLevel)
		}
	}
	var escEvents int64
	db.Model(&models.ApprovalEvent{}).Where("event_type = 'ESCALATED'").Count(&escEvents)
	if escEvents != 3 {
		t.Fatalf("expected strictly 3 ESCALATED events, got %d", escEvents)
	}
}
