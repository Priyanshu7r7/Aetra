package worker

const (
	TaskGeneratePDF = "task:generate_pdf"
)

type GeneratePDFPayload struct {
	UserID uint `json:"user_id"`
	DocID  uint `json:"doc_id"`
}
