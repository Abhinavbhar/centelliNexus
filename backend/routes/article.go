package routes

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

func GetArticle(db *pgxpool.Pool) fiber.Handler {
	return func(c *fiber.Ctx) error {

		// Get article ID from URL
		articleID, err := strconv.ParseInt(c.Params("id"), 10, 64)
		if err != nil || articleID <= 0 {
			return c.Status(400).JSON(fiber.Map{
				"success": false,
				"message": "Invalid article ID",
			})
		}

		query := `
			SELECT
				a.id,
				a.title,
				a.description,
				a.content,
				COALESCE(a.images, ARRAY[]::TEXT[]),
				COALESCE(a.image_types, ARRAY[]::TEXT[]),
				a.created_at,
				a.updated_at,
				COALESCE(u.id, 0),
				COALESCE(u.username, ''),
				COALESCE(u.name, ''),
				COUNT(au.id) AS upvotes

			FROM articles a

			LEFT JOIN users u
				ON a.user_id = u.id

			LEFT JOIN article_upvotes au
				ON a.id = au.article_id

			WHERE a.id = $1

			GROUP BY a.id, u.id
		`

		var (
			id          int64
			title       string
			description string
			content     string
			images      []string
			imageTypes  []string
			createdAt   interface{}
			updatedAt   interface{}
			userID      int64
			username    string
			name        string
			upvotes     int64
		)

		err = db.QueryRow(
			c.Context(),
			query,
			articleID,
		).Scan(
			&id,
			&title,
			&description,
			&content,
			&images,
			&imageTypes,
			&createdAt,
			&updatedAt,
			&userID,
			&username,
			&name,
			&upvotes,
		)

		if err != nil {
			return c.Status(404).JSON(fiber.Map{
				"success": false,
				"message": "Article not found",
			})
		}

		return c.JSON(fiber.Map{
			"success": true,
			"data": fiber.Map{
				"id":          id,
				"title":       title,
				"description": description,
				"content":     content,
				"images":      images,
				"imageTypes":  imageTypes,
				"createdAt":   createdAt,
				"updatedAt":   updatedAt,
				"author": fiber.Map{
					"id":       userID,
					"username": username,
					"name":     name,
				},
				"upvotes": upvotes,
			},
		})
	}
}
