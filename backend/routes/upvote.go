package routes

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func UpvoteArticle(db *pgxpool.Pool) fiber.Handler {
	return func(c *fiber.Ctx) error {

		// Get authenticated user ID
		userID, ok := c.Locals("user_id").(int64)
		if !ok {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"error":   "Unauthorized",
			})
		}

		// Get article ID
		fmt.Println("Hello", c.Queries())
		articleID, err := strconv.ParseInt(c.Query("articleId"), 10, 64)
		if err != nil || articleID <= 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "Valid articleId is required",
			})
		}

		ctx, cancel := context.WithTimeout(c.UserContext(), 5*time.Second)
		defer cancel()

		tx, err := db.Begin(ctx)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{
				"success": false,
				"error":   "Failed to start transaction",
			})
		}
		defer tx.Rollback(ctx)

		// Check whether article exists and lock its row
		var id int64

		err = tx.QueryRow(ctx,
			`SELECT id FROM articles WHERE id = $1 FOR UPDATE`,
			articleID,
		).Scan(&id)

		if err == pgx.ErrNoRows {
			return c.Status(404).JSON(fiber.Map{
				"success": false,
				"error":   "Article not found",
			})
		}

		if err != nil {
			return c.Status(500).JSON(fiber.Map{
				"success": false,
				"error":   "Failed to find article",
			})
		}

		// Insert upvote
		var upvoteID int64

		err = tx.QueryRow(ctx, `
			INSERT INTO article_upvotes (article_id, user_id)
			VALUES ($1, $2)
			ON CONFLICT (article_id, user_id) DO NOTHING
			RETURNING id
		`, articleID, userID).Scan(&upvoteID)

		if err == pgx.ErrNoRows {
			return c.Status(409).JSON(fiber.Map{
				"success": false,
				"error":   "You have already upvoted this article",
			})
		}

		if err != nil {
			return c.Status(500).JSON(fiber.Map{
				"success": false,
				"error":   "Failed to upvote article",
			})
		}

		// Increment article upvote count
		var upvotes int64

		err = tx.QueryRow(ctx, `
			UPDATE articles
			SET upvotes = upvotes + 1
			WHERE id = $1
			RETURNING upvotes
		`, articleID).Scan(&upvotes)

		if err != nil {
			return c.Status(500).JSON(fiber.Map{
				"success": false,
				"error":   "Failed to update upvote count",
			})
		}

		if err := tx.Commit(ctx); err != nil {
			return c.Status(500).JSON(fiber.Map{
				"success": false,
				"error":   "Transaction failed",
			})
		}

		return c.Status(200).JSON(fiber.Map{
			"success":   true,
			"message":   "Article upvoted successfully",
			"articleId": articleID,
			"upvotes":   upvotes,
			"upvoted":   true,
		})
	}
}
