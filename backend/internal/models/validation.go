package models

// ValidationError represents a specific missing or invalid field required for document generation.
type ValidationError struct {
	FieldName    string `json:"field_name"`
	CurrentValue string `json:"current_value"`
	FixLocation  string `json:"fix_location"`
	Message      string `json:"message"`
}

type ValidationErrors struct {
	Errors []ValidationError `json:"errors"`
}

func (v ValidationErrors) Error() string {
	return "validation failed"
}
