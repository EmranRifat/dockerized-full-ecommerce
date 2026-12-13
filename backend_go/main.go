package main

import (
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"

	"go-fiber-api/cache"
	"go-fiber-api/config"
	"go-fiber-api/database"
	"go-fiber-api/logger"
	"go-fiber-api/middleware"
	"go-fiber-api/realtime"
	"go-fiber-api/routes"
	"go-fiber-api/security"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	fiberlogger "github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/template/html/v2"
)

func main() {

	// Load environment variables properly
	if err := godotenv.Load(); err != nil {
		log.Println("⚠️.env file not loaded")
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal("Config load failed:", err)
	}
	jwtm := security.NewJWTManager(cfg.JWTSecret, cfg.JWTExpiresHours)

	// DB connect
	db, err := database.ConnectDB()
	if err != nil {
		logger.Error("Failed to connect to database", err)
		return
	}

	if err := database.Ping(db); err != nil {
		logger.Error("DB ping failed", err)
		return
	}

	logger.Success("DB Connection OK 👍")

	//================Redis connect=============
	if err := cache.Connect(
		cfg.RedisAddr,
		cfg.RedisPassword,
		cfg.RedisDB,
	); err != nil {
		log.Printf("⚠️ Redis unavailable at %s (%v) — continuing without Redis cache", cfg.RedisAddr, err)
	} else {
		defer cache.Close()
		log.Println("Redis connected successfully")
	}
	// Auto migrate

	// Setup HTML Engine
	engine := html.New("./views", ".html")

	app := fiber.New(fiber.Config{
		AppName:   "Go Fiber API",
		Views:     engine,
		BodyLimit: 20 * 1024 * 1024, // 20 MB for product image uploads
	})

	app.Use(fiberlogger.New())

	app.Use(cors.New(cors.Config{
		AllowOrigins:  "*",
		AllowHeaders:  "Origin, Content-Type, Accept, Authorization",
		AllowMethods:  "GET,POST,PUT,PATCH,DELETE,OPTIONS",
		ExposeHeaders: "X-Cache",
	}))

	// Persist all /api/* request & response logs to PostgreSQL
	app.Use(middleware.APILogger(db))

	if err := os.MkdirAll("./uploads/products", 0755); err != nil {
		log.Println("⚠️ Failed to create uploads directory:", err)
	}
	app.Static("/uploads", "./uploads")

	// Routes
	app.Get("/api/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	//  render HTML from View page

	// app.Get("/view", func(c *fiber.Ctx) error {
	// 	return c.Render("index", fiber.Map{})
	// })

	app.Get("/", func(c *fiber.Ctx) error {
		return c.SendString("🚀 Go Fiber API running...")
	})

	app.Get("/api/db/ping", func(c *fiber.Ctx) error {
		if err := database.Ping(db); err != nil {
			return c.Status(500).JSON(fiber.Map{"db": "down", "detail": err.Error()})
		}
		return c.JSON(fiber.Map{"db": "ok"})
	})

	// Socket.IO Real-Time Notification Hub
	notificationHub := realtime.NewNotificationHub()
	defer notificationHub.Close()
	notificationHub.Mount(app)

	routes.ManageRoutes(app, jwtm, db, cache.Client, notificationHub)

	addr := fmt.Sprintf(":%s", cfg.AppPort)
	logger.Success(fmt.Sprintf("🚀Server is running at http://localhost%s", addr))

	if err := app.Listen(addr); err != nil {
		logger.Error("Failed to start server", err)
		return
	}
}
