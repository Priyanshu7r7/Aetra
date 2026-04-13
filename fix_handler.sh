sed -i '/type LeadHandler struct/i \
func getTargetFirmID(c \*gin.Context) uint {\
	if firmID, exists := c.Get("firm_id"); exists {\
		return firmID.(uint)\
	}\
	userID, _ := c.Get("user_id")\
	return userID.(uint)\
}\
' backend/internal/handler/lead_handler.go

sed -i 's/leads, err := h.service.GetAllLeads()/leads, err := h.service.GetAllLeads(getTargetFirmID(c))/' backend/internal/handler/lead_handler.go

sed -i 's/lead, err := h.service.GetLeadByID(uint(id))/lead, err := h.service.GetLeadByID(getTargetFirmID(c), uint(id))/' backend/internal/handler/lead_handler.go

sed -i 's/\tvar lead models.Lead/\tvar lead models.Lead\n\tuserID, _ := c.Get("user_id")\n\tlead.UserID = userID.(uint)\n\tlead.FirmID = getTargetFirmID(c)/' backend/internal/handler/lead_handler.go

sed -i 's/h.service.UpdateLeadStatus(uint(id)/h.service.UpdateLeadStatus(getTargetFirmID(c), uint(id)/' backend/internal/handler/lead_handler.go

sed -i 's/leads, err := h.service.GetDeletedLeads()/leads, err := h.service.GetDeletedLeads(getTargetFirmID(c))/' backend/internal/handler/lead_handler.go

sed -i 's/err := h.service.BulkDeleteLeads(input.IDs)/err := h.service.BulkDeleteLeads(getTargetFirmID(c), input.IDs)/' backend/internal/handler/lead_handler.go

sed -i 's/h.service.RestoreLead(uint(id))/h.service.RestoreLead(getTargetFirmID(c), uint(id))/' backend/internal/handler/lead_handler.go

sed -i 's/err := h.service.RestoreRecycleBin()/err := h.service.RestoreRecycleBin(getTargetFirmID(c))/' backend/internal/handler/lead_handler.go

sed -i 's/err := h.service.EmptyRecycleBin()/err := h.service.EmptyRecycleBin(getTargetFirmID(c))/' backend/internal/handler/lead_handler.go

sed -i 's/err := h.service.PermanentDeleteLead(uint(id))/err := h.service.PermanentDeleteLead(getTargetFirmID(c), uint(id))/' backend/internal/handler/lead_handler.go

sed -i 's/lead, err := h.service.UpdateLeadDetails(uint(id)/lead, err := h.service.UpdateLeadDetails(getTargetFirmID(c), uint(id)/' backend/internal/handler/lead_handler.go

