package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/hibiken/asynq"
	"exim-backend/internal/service"
)

type TaskServer struct {
	server       *asynq.Server
	mux          *asynq.ServeMux
	enabled      bool
	
	// Services required by tasks
	docService *service.GeneratedDocService
}

func NewTaskServer(redisOpt asynq.RedisClientOpt, enabled bool, docSvc *service.GeneratedDocService) *TaskServer {
	if !enabled {
		return &TaskServer{enabled: false}
	}

	server := asynq.NewServer(
		redisOpt,
		asynq.Config{
			// Specify how many concurrent workers to use
			Concurrency: 10,
			Queues: map[string]int{
				"critical": 6,
				"default":  3,
				"low":      1,
			},
		},
	)

	mux := asynq.NewServeMux()
	
	ts := &TaskServer{
		server:     server,
		mux:        mux,
		enabled:    true,
		docService: docSvc,
	}

	// Register task handlers
	mux.HandleFunc(TaskGeneratePDF, ts.HandleGeneratePDFTask)

	return ts
}

func (s *TaskServer) Start() error {
	if !s.enabled {
		log.Println("[TaskServer] Async queue is disabled. Worker not starting.")
		return nil
	}
	
	log.Println("[TaskServer] Starting background job worker...")
	return s.server.Start(s.mux)
}

func (s *TaskServer) Stop() {
	if s.enabled && s.server != nil {
		s.server.Shutdown()
	}
}

func (s *TaskServer) HandleGeneratePDFTask(ctx context.Context, t *asynq.Task) error {
	var payload GeneratePDFPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("json.Unmarshal failed: %v: %w", err, asynq.SkipRetry)
	}

	log.Printf("[TaskServer] Generating PDF for DocID: %d", payload.DocID)

	// We don't need to capture the bytes here, as GeneratePDF internally saves to DB and R2
	_, _, err := s.docService.GeneratePDF(payload.UserID, payload.DocID)
	if err != nil {
		log.Printf("[TaskServer] Error generating PDF for DocID %d: %v", payload.DocID, err)
		return err // Will be retried if not SkipRetry
	}

	log.Printf("[TaskServer] Successfully generated PDF for DocID: %d", payload.DocID)
	return nil
}
