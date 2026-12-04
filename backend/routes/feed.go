package routes

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

func GetTopFeed(db *pgxpool.Pool) fiber.Handler {
	return func(c *fiber.Ctx) error {

		limit, err := strconv.Atoi(c.Query("limit", "20"))
		if err != nil || limit < 1 || limit > 50 {
			limit = 20
		}

		offset, err := strconv.Atoi(c.Query("offset", "0"))
		if err != nil || offset < 0 {
			offset = 0
		}

		query := `
			SELECT
				a.id,
				a.title,
				a.description,
				a.content,
				a.images,
				a.image_types,
				a.created_at,
				a.updated_at,
				COALESCE(a.user_id, 0),
				COALESCE(u.username, ''),
				COALESCE(u.name, ''),
				COUNT(au.id) AS upvotes

			FROM articles a

			LEFT JOIN users u
				ON a.user_id = u.id

			LEFT JOIN article_upvotes au
				ON a.id = au.article_id

			GROUP BY a.id, u.id

			ORDER BY upvotes DESC, a.created_at DESC

			LIMIT $1 OFFSET $2
		`

		rows, err := db.Query(c.Context(), query, limit, offset)

		if err != nil {
			return c.Status(500).JSON(fiber.Map{
				"success": false,
				"message": "Failed to fetch feed",
			})
		}

		defer rows.Close()

		articles := []fiber.Map{}

		for rows.Next() {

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

			err := rows.Scan(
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
				return c.Status(500).JSON(fiber.Map{
					"success": false,
					"message": "Failed to process articles",
				})
			}

			articles = append(articles, fiber.Map{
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
			})
		}

		if err := rows.Err(); err != nil {
			return c.Status(500).JSON(fiber.Map{
				"success": false,
				"message": "Error reading feed",
			})
		}

		return c.JSON(fiber.Map{
			"success": true,
			"count":   len(articles),
			"limit":   limit,
			"offset":  offset,
			"data":    articles,
		})
	}
}
