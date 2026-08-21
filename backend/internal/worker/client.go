package worker

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/hibiken/asynq"
)

type TaskClient struct {
	client  *asynq.Client
	enabled bool
}

func NewTaskClient(redisOpt asynq.RedisClientOpt, enabled bool) *TaskClient {
	if !enabled {
		return &TaskClient{enabled: false}
	}
	
	client := asynq.NewClient(redisOpt)
	return &TaskClient{
		client:  client,
		enabled: true,
	}
}

func (c *TaskClient) IsEnabled() bool {
	return c != nil && c.enabled
}

func (c *TaskClient) EnqueueGeneratePDF(userID uint, docID uint) (*asynq.TaskInfo, error) {
	if !c.enabled {
		return nil, fmt.Errorf("async queue is disabled")
	}

	payload, err := json.Marshal(GeneratePDFPayload{UserID: userID, DocID: docID})
	if err != nil {
		return nil, err
	}

	task := asynq.NewTask(TaskGeneratePDF, payload, asynq.MaxRetry(3), asynq.Timeout(5*time.Minute))
	info, err := c.client.Enqueue(task)
	if err != nil {
		return nil, fmt.Errorf("could not enqueue task: %v", err)
	}

	log.Printf("[TaskClient] Enqueued task: id=%s queue=%s", info.ID, info.Queue)
	return info, nil
}

func (c *TaskClient) GetJobStatus(jobID string, inspector *asynq.Inspector) (*asynq.TaskInfo, error) {
	if !c.enabled || inspector == nil {
		return nil, fmt.Errorf("async queue is disabled")
	}
	
	// This finds the task regardless of whether it's active, pending, or completed
	// If it's archived/completed, we'll need a different approach, or rely on the DB.
	// We'll query it for simplicity.
	info, err := inspector.GetTaskInfo("default", jobID)
	return info, err
}
