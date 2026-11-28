package controller

import (
	"context"
	"net/http"
	"time"

	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const dependencyCheckTimeout = 2 * time.Second

type HealthController interface {
	Check(ctx *gin.Context)
}

type healthController struct {
	startTime time.Time
	db        *gorm.DB
	redis     redisProvider.RedisService
}

func NewHealthController(db *gorm.DB, redis redisProvider.RedisService) HealthController {
	return &healthController{
		startTime: time.Now(),
		db:        db,
		redis:     redis,
	}
}

// Check godoc
// @Summary      Health Check
// @Description  Verifica el servidor, PostgreSQL y Redis. Responde 503 si alguna dependencia falla
// @Tags         health
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Failure      503  {object}  map[string]interface{}
// @Router       /health [get]
func (c *healthController) Check(ctx *gin.Context) {
	checkContext, cancel := context.WithTimeout(ctx.Request.Context(), dependencyCheckTimeout)
	defer cancel()

	checks := gin.H{
		"postgres": c.checkPostgres(checkContext),
		"redis":    c.checkRedis(checkContext),
	}

	isHealthy := true
	for _, result := range checks {
		if result != "ok" {
			isHealthy = false
		}
	}

	statusCode := http.StatusOK
	message := "El servidor está corriendo correctamente"
	if !isHealthy {
		statusCode = http.StatusServiceUnavailable
		message = "Una o más dependencias no responden"
	}

	ctx.JSON(statusCode, gin.H{
		"status":    isHealthy,
		"message":   message,
		"uptime":    time.Since(c.startTime).String(),
		"timestamp": time.Now().Format(time.RFC3339),
		"checks":    checks,
	})
}

func (c *healthController) checkPostgres(ctx context.Context) string {
	if c.db == nil {
		return "no configurado"
	}
	sqlDB, err := c.db.DB()
	if err != nil {
		return "error: " + err.Error()
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return "error: " + err.Error()
	}
	return "ok"
}

func (c *healthController) checkRedis(ctx context.Context) string {
	if c.redis == nil {
		return "no configurado"
	}
	if err := c.redis.Client().Ping(ctx).Err(); err != nil {
		return "error: " + err.Error()
	}
	return "ok"
}
