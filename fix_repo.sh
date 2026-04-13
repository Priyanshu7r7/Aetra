sed -i 's/func (r \*LeadRepository) FindAll()/func (r *LeadRepository) FindAll(firmID uint)/' backend/internal/repository/lead_repo.go
sed -i 's/Find(&leads).Error/Where("firm_id = ?", firmID).Find(\&leads).Error/' backend/internal/repository/lead_repo.go

sed -i 's/func (r \*LeadRepository) FindAllDeleted()/func (r *LeadRepository) FindAllDeleted(firmID uint)/' backend/internal/repository/lead_repo.go
sed -i 's/Where("deleted_at IS NOT NULL")/Where("firm_id = ? AND leads.deleted_at IS NOT NULL", firmID)/' backend/internal/repository/lead_repo.go

sed -i 's/func (r \*LeadRepository) FindByID(id uint)/func (r *LeadRepository) FindByID(firmID uint, id uint)/' backend/internal/repository/lead_repo.go
sed -i 's/First(&lead, id)/Where("firm_id = ?", firmID).First(\&lead, id)/' backend/internal/repository/lead_repo.go

sed -i 's/func (r \*LeadRepository) DeleteBulk(ids \[\]uint)/func (r *LeadRepository) DeleteBulk(firmID uint, ids []uint)/' backend/internal/repository/lead_repo.go
sed -i 's/Delete(&models.Lead{}, ids)/Where("firm_id = ?", firmID).Delete(\&models.Lead{}, ids)/' backend/internal/repository/lead_repo.go

sed -i 's/func (r \*LeadRepository) Restore(id uint)/func (r *LeadRepository) Restore(firmID uint, id uint)/' backend/internal/repository/lead_repo.go
sed -i 's/Where("id = ?", id)/Where("firm_id = ? AND id = ?", firmID, id)/' backend/internal/repository/lead_repo.go

sed -i 's/func (r \*LeadRepository) EmptyAllDeleted()/func (r *LeadRepository) EmptyAllDeleted(firmID uint)/' backend/internal/repository/lead_repo.go
sed -i 's/Where("deleted_at IS NOT NULL")/Where("firm_id = ? AND deleted_at IS NOT NULL", firmID)/' backend/internal/repository/lead_repo.go

sed -i 's/func (r \*LeadRepository) RestoreAllDeleted()/func (r *LeadRepository) RestoreAllDeleted(firmID uint)/' backend/internal/repository/lead_repo.go
# DeletePermanently
sed -i 's/func (r \*LeadRepository) DeletePermanently(id uint)/func (r *LeadRepository) DeletePermanently(firmID uint, id uint)/' backend/internal/repository/lead_repo.go
sed -i 's/Delete(&models.Lead{}, id)/Where("firm_id = ?", firmID).Delete(\&models.Lead{}, id)/' backend/internal/repository/lead_repo.go

