package main

import (
	"log"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/glebarez/sqlite"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/session"
	"github.com/gofiber/template/html/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type User struct {
	ID        uint           `gorm:"primaryKey"`
	Email     string         `gorm:"uniqueIndex;size:255"`
	Phone     string         `gorm:"size:20"`
	Password  string         `gorm:"size:255"`
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type AuthResponse struct {
	Success bool              `json:"success"`
	Message string            `json:"message"`
	Errors  []ValidationError `json:"errors,omitempty"`
}

var (
	db    *gorm.DB
	store *session.Store
)

func main() {
	initDatabase()

	engine := html.New("./templates", ".html")
	engine.Reload(true)

	app := fiber.New(fiber.Config{
		Views:       engine,
		ViewsLayout: "",
	})

	store = session.New(session.Config{
		Expiration:     24 * time.Hour,
		CookieHTTPOnly: true,
		CookieSecure:   false,
	})

	app.Use(logger.New())

	app.Get("/", func(c *fiber.Ctx) error {
		return c.Redirect("/login")
	})

	app.Get("/login", guestOnly, renderLogin)
	app.Post("/api/login", handleLogin)

	app.Get("/register", guestOnly, renderRegister)
	app.Post("/api/register", handleRegister)

	app.Post("/api/validate-field", validateField)

	app.Get("/dashboard", authRequired, renderDashboard)
	app.Post("/logout", handleLogout)

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	log.Printf("🧬 DNA Auth Server starting on port %s", port)
	log.Fatal(app.Listen(":" + port))
}

func initDatabase() {
	var err error
	db, err = gorm.Open(sqlite.Open("dna_auth.db"), &gorm.Config{})
	if err != nil {
		log.Fatal("Failed to connect database:", err)
	}

	db.AutoMigrate(&User{})

	var count int64
	db.Model(&User{}).Count(&count)
	if count == 0 {
		hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("genome2024"), bcrypt.DefaultCost)
		demoUser := User{
			Email:    "helix@dna-lab.io",
			Phone:    "+1 (555) 867-5309",
			Password: string(hashedPassword),
		}
		db.Create(&demoUser)
		log.Println("🧬 Demo user created: helix@dna-lab.io / genome2024")
	}
}

func guestOnly(c *fiber.Ctx) error {
	sess, err := store.Get(c)
	if err != nil {
		return c.Next()
	}
	if sess.Get("user_id") != nil {
		return c.Redirect("/dashboard")
	}
	return c.Next()
}

func authRequired(c *fiber.Ctx) error {
	sess, err := store.Get(c)
	if err != nil {
		return c.Redirect("/login")
	}
	if sess.Get("user_id") == nil {
		return c.Redirect("/login")
	}
	return c.Next()
}

func renderLogin(c *fiber.Ctx) error {
	return c.Render("login", fiber.Map{
		"Title": "DNA Authentication",
	})
}

func renderRegister(c *fiber.Ctx) error {
	return c.Render("register", fiber.Map{
		"Title": "DNA Registration",
	})
}

func renderDashboard(c *fiber.Ctx) error {
	sess, _ := store.Get(c)
	userID := sess.Get("user_id")

	var user User
	db.First(&user, userID)

	return c.Render("dashboard", fiber.Map{
		"Title": "Genome Dashboard",
		"User":  user,
	})
}

func handleLogin(c *fiber.Ctx) error {
	type LoginRequest struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	var req LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(AuthResponse{
			Success: false,
			Message: "Invalid request format",
		})
	}

	var errors []ValidationError

	email := strings.TrimSpace(strings.ToLower(req.Email))
	if email == "" {
		errors = append(errors, ValidationError{Field: "email", Message: "Email sequence required"})
	} else if !isValidEmail(email) {
		errors = append(errors, ValidationError{Field: "email", Message: "Invalid genetic marker format"})
	}

	if req.Password == "" {
		errors = append(errors, ValidationError{Field: "password", Message: "Access code required"})
	}

	if len(errors) > 0 {
		return c.Status(422).JSON(AuthResponse{
			Success: false,
			Message: "Validation failed",
			Errors:  errors,
		})
	}

	var user User
	result := db.Where("email = ?", email).First(&user)
	if result.Error != nil {
		return c.Status(401).JSON(AuthResponse{
			Success: false,
			Message: "DNA sequence not found in database",
			Errors:  []ValidationError{{Field: "email", Message: "Unknown genetic signature"}},
		})
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return c.Status(401).JSON(AuthResponse{
			Success: false,
			Message: "Access code mismatch",
			Errors:  []ValidationError{{Field: "password", Message: "Invalid access sequence"}},
		})
	}

	sess, _ := store.Get(c)
	sess.Set("user_id", user.ID)
	sess.Save()

	return c.JSON(AuthResponse{
		Success: true,
		Message: "Genome verified. Access granted.",
	})
}

func handleRegister(c *fiber.Ctx) error {
	type RegisterRequest struct {
		Email           string `json:"email"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
	}

	var req RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(AuthResponse{
			Success: false,
			Message: "Invalid request format",
		})
	}

	var errors []ValidationError

	email := strings.TrimSpace(strings.ToLower(req.Email))
	if email == "" {
		errors = append(errors, ValidationError{Field: "email", Message: "Email sequence required"})
	} else if !isValidEmail(email) {
		errors = append(errors, ValidationError{Field: "email", Message: "Invalid genetic marker format"})
	} else {
		var existing User
		if db.Where("email = ?", email).First(&existing).Error == nil {
			errors = append(errors, ValidationError{Field: "email", Message: "DNA sequence already registered"})
		}
	}

	passwordStrength, passwordErrors := validatePassword(req.Password)
	if passwordStrength < 3 {
		for _, pe := range passwordErrors {
			errors = append(errors, ValidationError{Field: "password", Message: pe})
		}
	}

	if req.Password != req.ConfirmPassword {
		errors = append(errors, ValidationError{Field: "confirm_password", Message: "Sequences do not match"})
	}

	if len(errors) > 0 {
		return c.Status(422).JSON(AuthResponse{
			Success: false,
			Message: "Validation failed",
			Errors:  errors,
		})
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(500).JSON(AuthResponse{
			Success: false,
			Message: "Failed to encode genetic sequence",
		})
	}

	user := User{
		Email:    email,
		Password: string(hashedPassword),
	}

	if result := db.Create(&user); result.Error != nil {
		return c.Status(500).JSON(AuthResponse{
			Success: false,
			Message: "Failed to store DNA record",
		})
	}

	sess, _ := store.Get(c)
	sess.Set("user_id", user.ID)
	sess.Save()

	return c.JSON(AuthResponse{
		Success: true,
		Message: "Genome registered successfully",
	})
}

func validateField(c *fiber.Ctx) error {
	type FieldValidation struct {
		Field string `json:"field"`
		Value string `json:"value"`
	}

	var req FieldValidation
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"valid": false, "message": "Invalid request"})
	}

	switch req.Field {
	case "email":
		email := strings.TrimSpace(strings.ToLower(req.Value))
		if email == "" {
			return c.JSON(fiber.Map{"valid": false, "message": "Email sequence required"})
		}
		if !isValidEmail(email) {
			return c.JSON(fiber.Map{"valid": false, "message": "Invalid genetic marker format"})
		}
		var existing User
		if db.Where("email = ?", email).First(&existing).Error == nil {
			return c.JSON(fiber.Map{"valid": false, "message": "DNA sequence already exists"})
		}
		return c.JSON(fiber.Map{"valid": true, "message": "Unique genetic marker ✓"})

	case "password":
		strength, errors := validatePassword(req.Value)
		if len(errors) > 0 {
			return c.JSON(fiber.Map{"valid": false, "message": errors[0], "strength": strength})
		}
		return c.JSON(fiber.Map{"valid": true, "message": "Strong genetic code ✓", "strength": strength})

	case "confirm_password":
		return c.JSON(fiber.Map{"valid": true, "message": ""})

	default:
		return c.JSON(fiber.Map{"valid": true, "message": ""})
	}
}

func handleLogout(c *fiber.Ctx) error {
	sess, err := store.Get(c)
	if err != nil {
		return c.Redirect("/login")
	}
	sess.Destroy()
	return c.Redirect("/login")
}

func isValidEmail(email string) bool {
	pattern := `^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`
	matched, _ := regexp.MatchString(pattern, email)
	return matched
}

func validatePassword(password string) (int, []string) {
	var errors []string
	strength := 0

	if len(password) >= 8 {
		strength++
	} else {
		errors = append(errors, "Minimum 8 nucleotides required")
	}

	hasUpper := false
	hasLower := false
	hasDigit := false
	hasSpecial := false

	for _, char := range password {
		switch {
		case unicode.IsUpper(char):
			hasUpper = true
		case unicode.IsLower(char):
			hasLower = true
		case unicode.IsDigit(char):
			hasDigit = true
		case unicode.IsPunct(char) || unicode.IsSymbol(char):
			hasSpecial = true
		}
	}

	if hasUpper {
		strength++
	} else {
		errors = append(errors, "Add uppercase base pair")
	}

	if hasLower {
		strength++
	}

	if hasDigit {
		strength++
	} else {
		errors = append(errors, "Add numeric codon")
	}

	if hasSpecial {
		strength++
	}

	return strength, errors
}
