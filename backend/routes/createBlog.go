package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxMarkdownSize = 2 * 1024 * 1024
	maxImageSize    = 5 * 1024 * 1024
	maxImages       = 10
)

type PythonEmbedResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
	Message string `json:"message"`
}

func CreateBlog(db *pgxpool.Pool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		ctx := c.UserContext()

		// Get authenticated user ID from JWT middleware.
		userID, ok := c.Locals("user_id").(int64)
		if !ok || userID <= 0 {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"error":   "Unauthorized",
			})
		}

		// Read article fields.
		title := strings.TrimSpace(c.FormValue("title"))
		description := strings.TrimSpace(c.FormValue("description"))

		if title == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "Title is required",
			})
		}

		if len(title) > 500 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "Title cannot exceed 500 characters",
			})
		}

		// Read Markdown file.
		markdownFile, err := c.FormFile("markdown")
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "Markdown file is required",
			})
		}

		ext := strings.ToLower(filepath.Ext(markdownFile.Filename))
		if ext != ".md" && ext != ".markdown" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "Only .md and .markdown files are allowed",
			})
		}

		markdown, err := readUpload(markdownFile, maxMarkdownSize)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "Could not read Markdown file or file exceeds 2 MB",
			})
		}

		if len(bytes.TrimSpace(markdown)) == 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "Markdown file is empty",
			})
		}

		// Read images.
		form, err := c.MultipartForm()
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "Invalid multipart form",
			})
		}

		imageFiles := form.File["images"]

		if len(imageFiles) > maxImages {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "Maximum 10 images are allowed",
			})
		}

		type uploadedImage struct {
			filename string
			mimeType string
			data     []byte
		}

		images := make([]uploadedImage, 0, len(imageFiles))

		allowedTypes := map[string]bool{
			"image/jpeg": true,
			"image/png":  true,
			"image/webp": true,
			"image/gif":  true,
		}

		for _, file := range imageFiles {
			data, readErr := readUpload(file, maxImageSize)
			if readErr != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
					"success": false,
					"error":   file.Filename + " exceeds 5 MB or could not be read",
				})
			}

			mimeType := http.DetectContentType(data)
			if !allowedTypes[mimeType] {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
					"success": false,
					"error":   "Unsupported image type: " + file.Filename,
				})
			}

			images = append(images, uploadedImage{
				filename: filepath.Base(file.Filename),
				mimeType: mimeType,
				data:     data,
			})
		}

		// Save article and images in one transaction.
		tx, err := db.Begin(ctx)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "Could not start database transaction",
			})
		}
		defer tx.Rollback(ctx)

		var blogID int64

		err = tx.QueryRow(ctx, `
			INSERT INTO articles (
				user_id,
				title,
				description,
				content,
				images,
				image_types
			)
			VALUES ($1, $2, $3, $4, '{}'::TEXT[], '{}'::TEXT[])
			RETURNING id
		`,
			userID,
			title,
			description,
			string(markdown),
		).Scan(&blogID)

		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "Failed to save article",
			})
		}

		for _, img := range images {
			_, err = tx.Exec(ctx, `
				INSERT INTO article_images (
					article_id,
					filename,
					mime_type,
					image_data
				)
				VALUES ($1, $2, $3, $4)
			`,
				blogID,
				img.filename,
				img.mimeType,
				img.data,
			)

			if err != nil {
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
					"success": false,
					"error":   "Failed to save article images",
				})
			}
		}

		if err = tx.Commit(ctx); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "Failed to commit article",
			})
		}

		// Ask Python to generate embeddings for this article.
		if err := createEmbeddings(ctx, blogID); err != nil {
			return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{
				"success":        false,
				"error":          "Failed to create embeddings",
				"articleCreated": true,
				"blogId":         blogID,
			})
		}

		// Only return success after Python confirms embedding success.
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{
			"success":         true,
			"message":         "Article created and embeddings generated successfully",
			"blogId":          blogID,
			"title":           title,
			"imageCount":      len(images),
			"embeddingStatus": "completed",
		})
	}
}

func readUpload(file *multipart.FileHeader, maxSize int64) ([]byte, error) {
	src, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer src.Close()

	data, err := io.ReadAll(io.LimitReader(src, maxSize+1))
	if err != nil {
		return nil, err
	}

	if int64(len(data)) > maxSize {
		return nil, fmt.Errorf("file exceeds maximum size")
	}

	return data, nil
}

func createEmbeddings(ctx context.Context, blogID int64) error {
	pythonURL := os.Getenv("PYTHON_EMBED_URL")
	if pythonURL == "" {
		pythonURL = "http://localhost:8080/blogs/embed"
	}

	payload, err := json.Marshal(map[string]int64{
		"blogId": blogID,
	})
	if err != nil {
		return err
	}

	requestCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(
		requestCtx,
		http.MethodPost,
		pythonURL,
		bytes.NewReader(payload),
	)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{
		Timeout: 90 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("python returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var result PythonEmbedResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("invalid Python response: %w", err)
	}

	if !result.Success {
		if result.Error != "" {
			return fmt.Errorf("python embedding failed: %s", result.Error)
		}
		if result.Message != "" {
			return fmt.Errorf("python embedding failed: %s", result.Message)
		}
		return fmt.Errorf("python did not confirm embedding success")
	}

	return nil
}
