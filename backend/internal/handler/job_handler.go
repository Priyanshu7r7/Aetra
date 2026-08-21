package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"

	"exim-backend/internal/worker"
)

type JobHandler struct {
	taskClient *worker.TaskClient
	inspector  *asynq.Inspector
}

func NewJobHandler(client *worker.TaskClient, redisOpt asynq.RedisClientOpt) *JobHandler {
	inspector := asynq.NewInspector(redisOpt)
	return &JobHandler{
		taskClient: client,
		inspector:  inspector,
	}
}

// GetJobStatus returns the status of an asynchronous job
// GET /api/jobs/:id
func (h *JobHandler) GetJobStatus(c *gin.Context) {
	jobID := c.Param("id")
	if jobID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Job ID is required"})
		return
	}

	info, err := h.taskClient.GetJobStatus(jobID, h.inspector)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job not found", "details": err.Error()})
		return
	}

	status := "processing"
	var url string

	switch info.State {
	case asynq.TaskStateCompleted:
		status = "completed"
		// If it's a PDF job, the client will need to poll the generated document endpoint 
		// to get the final PDF since we don't store the URL in the job result here.
		// However, a robust implementation might write the final URL to the Task Result.
	case asynq.TaskStateRetry:
		status = "processing" // Still retrying
	case asynq.TaskStateArchived:
		status = "failed" // Usually exhausted retries
	}

	c.JSON(http.StatusOK, gin.H{
		"job_id": info.ID,
		"status": status,
		"url":    url, // The frontend will likely fetch from the normal endpoints once completed
	})
}
