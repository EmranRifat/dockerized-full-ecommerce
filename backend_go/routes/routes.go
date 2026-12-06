// routes/routes.go
package routes

import (
	"go-fiber-api/controllers"
	"go-fiber-api/handlers"
	"go-fiber-api/middleware"
	"go-fiber-api/security"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)


func ManageRoutes(app *fiber.App, jwtm *security.JWTManager, db *gorm.DB, redisClient *redis.Client) {
	
	api := app.Group("/api")
	// Auth (public)
	api.Post("/auth/register", controllers.RegisterDB(db))
	api.Post("/auth/login", controllers.LoginDB(jwtm, db))
	
	// Products (PUBLIC)
	api.Get("/product", controllers.ListProductsWithRedisCache(db, redisClient))

	// Detail
	api.Get("/product/:id", controllers.GetProductByIDDB(db))

	// Create
	api.Post("/product", controllers.CreateProductDB(db))

	// Partial update (status, stock, price, etc.) & Delete
	api.Patch("/product/:id", controllers.PatchProductDB(db))
	api.Delete("/product/:id", controllers.DeleteProductDB(db))

	// Orders (PUBLIC)
	api.Get("/orders", handlers.GetAllOrders(db))
	api.Get("/orders/:id", handlers.GetOrderByID(db))
	api.Post("/orders", handlers.CreateOrder(db))
	api.Patch("/orders/:id", handlers.UpdateOrderStatus(db))
	api.Delete("/orders/:id", handlers.DeleteOrder(db))

	// -------- Weather (public) --------
	api.Get("/weather",                    controllers.ListWeatherDB(db))          // list + filters
	api.Get("/weather/:id",                controllers.GetWeatherByIDDB(db))       // by numeric ID
	api.Get("/weather/division/:division", controllers.GetWeatherByDivisionDB(db)) // by division name

	// -------- API Request/Response Logs --------
	api.Get("/logs", handlers.GetAPILogs(db))
	api.Get("/logs/:id", handlers.GetAPILogByID(db))
	api.Delete("/logs", handlers.ClearAPILogs(db))
	api.Delete("/logs/:id", handlers.DeleteAPILog(db))

	
	// Who am I (protected)
	api.Get("/me", middleware.Protect(jwtm), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"subject": c.Locals("sub"),
			"email":   c.Locals("email"),
		})
	})
}
