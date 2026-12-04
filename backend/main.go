package main

import (
	"backend/backend/middleware"
	"backend/backend/routes"
	"log"
	"os"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

var db *pgxpool.Pool

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found; using environment variables")
	}

	// Connect to PostgreSQL
	var err error

	db, err = ConnectDB()

	if err != nil {
		log.Fatal("Database connection failed: ", err)
	}
	defer db.Close()

	// Initialize Fiber
	app := fiber.New(fiber.Config{
		AppName:      "Blogging Platform API",
		ServerHeader: "Fiber",
		BodyLimit:    10 * 1024 * 1024,
	})

	// Global middleware
	app.Use(logger.New())
	app.Use(recover.New())

	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "ok",
		})
	})

	// Public routes
	app.Post("/signup", routes.Signup(db))
	app.Post("/login", routes.Login(db))

	app.Get("/feed/top", routes.GetTopFeed(db))
	app.Get("/article/:id", routes.GetArticle(db))

	// AI Search with rate limiting
	app.Post("/search",
		limiter.New(limiter.Config{
			Max:        10,
			Expiration: time.Minute,
			LimitReached: func(c *fiber.Ctx) error {
				c.Set("Retry-After", "60")

				return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
					"error":      "RATE_LIMIT_EXCEEDED",
					"message":    "Too many search requests. Try again later.",
					"retryAfter": 60,
				})
			},
		}),
		routes.Search(),
	)

	// Protected routes
	protected := app.Group("/", middleware.AuthMiddleware)

	//protected.Get("/article/upvote", UpvoteArticle)
	protected.Post("/article/upload", routes.CreateBlog(db))

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	log.Println("Server starting on port", port)

	if err := app.Listen(":" + port); err != nil {
		log.Fatal("Server failed: ", err)
	}
}
