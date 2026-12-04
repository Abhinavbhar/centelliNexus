package routes

import (
	"errors"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type SignupRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

type SignupResponse struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
}

func Signup(db *pgxpool.Pool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var req SignupRequest

		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "INVALID_REQUEST", "message": "Invalid JSON request",
			})
		}

		req.Username = strings.TrimSpace(req.Username)
		req.Name = strings.TrimSpace(req.Name)

		if req.Username == "" || req.Password == "" || req.Name == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "MISSING_FIELDS", "message": "Username, password and name are required",
			})
		}

		if len(req.Username) < 3 || len(req.Username) > 50 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "INVALID_USERNAME", "message": "Username must be between 3 and 50 characters",
			})
		}

		if len(req.Name) > 100 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "INVALID_NAME", "message": "Name cannot exceed 100 characters",
			})
		}

		if len(req.Password) < 8 || len(req.Password) > 72 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "INVALID_PASSWORD", "message": "Password must be between 8 and 72 bytes",
			})
		}

		hashedPassword, err := bcrypt.GenerateFromPassword(
			[]byte(req.Password),
			bcrypt.DefaultCost,
		)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "PASSWORD_HASH_FAILED", "message": "Could not securely process password",
			})
		}

		var user SignupResponse

		err = db.QueryRow(
			c.Context(),
			`INSERT INTO users (username, password_hash, name)
			 VALUES ($1, $2, $3)
			 RETURNING id, username, name`,
			req.Username,
			string(hashedPassword),
			req.Name,
		).Scan(&user.ID, &user.Username, &user.Name)

		if err != nil {
			var pgErr *pgconn.PgError

			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return c.Status(fiber.StatusConflict).JSON(fiber.Map{
					"error": "USERNAME_EXISTS", "message": "Username is already taken",
				})
			}

			if errors.Is(err, pgx.ErrNoRows) {
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
					"error": "USER_CREATION_FAILED", "message": "Could not create user",
				})
			}

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "DATABASE_ERROR", "message": "Could not create user",
			})
		}

		return c.Status(fiber.StatusCreated).JSON(user)
	}
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token string         `json:"token"`
	User  SignupResponse `json:"user"`
}

type Claims struct {
	UserID int64 `json:"userId"`
	jwt.RegisteredClaims
}

func Login(db *pgxpool.Pool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var req LoginRequest

		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":   "INVALID_REQUEST",
				"message": "Invalid JSON request",
			})
		}

		req.Username = strings.TrimSpace(req.Username)

		if req.Username == "" || req.Password == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":   "MISSING_FIELDS",
				"message": "Username and password are required",
			})
		}

		var user SignupResponse
		var passwordHash string

		err := db.QueryRow(
			c.Context(),
			`SELECT id, username, name, password_hash
			 FROM users
			 WHERE username = $1`,
			req.Username,
		).Scan(
			&user.ID,
			&user.Username,
			&user.Name,
			&passwordHash,
		)

		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
					"error":   "INVALID_CREDENTIALS",
					"message": "Invalid username or password",
				})
			}

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error":   "DATABASE_ERROR",
				"message": "Could not process login",
			})
		}

		if err := bcrypt.CompareHashAndPassword(
			[]byte(passwordHash),
			[]byte(req.Password),
		); err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error":   "INVALID_CREDENTIALS",
				"message": "Invalid username or password",
			})
		}

		secret := os.Getenv("JWT_SECRET")
		if secret == "" {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error":   "JWT_CONFIG_ERROR",
				"message": "Authentication is not configured",
			})
		}

		now := time.Now()

		claims := Claims{
			UserID: user.ID,
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(now.Add(24 * time.Hour)),
				IssuedAt:  jwt.NewNumericDate(now),
			},
		}

		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

		tokenString, err := token.SignedString([]byte(secret))
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error":   "TOKEN_GENERATION_FAILED",
				"message": "Could not generate authentication token",
			})
		}

		return c.Status(fiber.StatusOK).JSON(LoginResponse{
			Token: tokenString,
			User:  user,
		})
	}
}
