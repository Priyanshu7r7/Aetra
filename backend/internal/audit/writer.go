package audit

import (
	"log"
	"time"

	"exim-backend/internal/models"

	"gorm.io/gorm"
)

// Writer is responsible for async, non-blocking writes of audit logs to the database.
type Writer struct {
	db       *gorm.DB
	logChan  chan models.AuditLog
	doneChan chan struct{}
}

// NewWriter creates a new audit log writer.
func NewWriter(db *gorm.DB) *Writer {
	return &Writer{
		db:       db,
		logChan:  make(chan models.AuditLog, 1000), // Buffer of 1000 logs
		doneChan: make(chan struct{}),
	}
}

// QueueLog pushes an audit log into the async queue. It returns immediately (O(1)).
func (w *Writer) QueueLog(auditLog models.AuditLog) {
	select {
	case w.logChan <- auditLog:
		// Successfully queued
	default:
		// Queue is full; drop the log to prevent blocking the HTTP response.
		// In an extreme DDOS, availability > audit logging.
		log.Println("WARNING: Audit log queue full. Dropping log:", auditLog.Action)
	}
}

// Start launches the background workers for flushing logs and daily cleanup.
func (w *Writer) Start() {
	go w.batchProcessor()
	go w.cleanupCron()
	// NOTE: Signal handling is done in main.go via graceful shutdown.
	// Call auditWriter.Stop() from main after receiving the OS signal.
}


// Stop gracefully flushes the remaining logs and shuts down.
func (w *Writer) Stop() {
	close(w.doneChan)
}

func (w *Writer) batchProcessor() {
	const batchSize = 50
	const flushInterval = 2 * time.Second

	var batch []models.AuditLog
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()

	for {
		select {
		case logItem := <-w.logChan:
			batch = append(batch, logItem)
			if len(batch) >= batchSize {
				w.flush(batch)
				batch = nil // Reset batch
			}
		case <-ticker.C:
			if len(batch) > 0 {
				w.flush(batch)
				batch = nil // Reset batch
			}
		case <-w.doneChan:
			// Graceful shutdown: Flush anything left in the batch
			if len(batch) > 0 {
				w.flush(batch)
			}
			// Drain anything left in the channel
			w.drainChannel()
			return
		}
	}
}

func (w *Writer) flush(batch []models.AuditLog) {
	if err := w.db.Create(&batch).Error; err != nil {
		log.Printf("ERROR: Failed to flush audit logs to DB: %v\n", err)
	}
}

func (w *Writer) drainChannel() {
	var finalBatch []models.AuditLog
	for {
		select {
		case logItem := <-w.logChan:
			finalBatch = append(finalBatch, logItem)
		default:
			if len(finalBatch) > 0 {
				w.flush(finalBatch)
			}
			return
		}
	}
}



func (w *Writer) cleanupCron() {
	// Run cleanup immediately on startup, then every 24 hours
	w.deleteOldLogs()
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			w.deleteOldLogs()
		case <-w.doneChan:
			return
		}
	}
}

func (w *Writer) deleteOldLogs() {
	ninetyDaysAgo := time.Now().Add(-90 * 24 * time.Hour)
	res := w.db.Where("created_at < ?", ninetyDaysAgo).Delete(&models.AuditLog{})
	if res.Error != nil {
		log.Printf("ERROR: Failed to clean up old audit logs: %v\n", res.Error)
	} else if res.RowsAffected > 0 {
		log.Printf("Audit Cleanup: Deleted %d logs older than 90 days\n", res.RowsAffected)
	}
}
