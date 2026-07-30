package main
import (
	"log"
	"exim-backend/internal/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)
func main() {
	dsn := "host=localhost user=yakuza password=exim_pass dbname=exim port=5432 sslmode=disable"
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	db.Model(&models.User{}).Where("email = ?", "admin@aetra.com").Update("password_hash", string(hash))
	log.Println("Password reset to password123")
}
