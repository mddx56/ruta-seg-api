package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/common-nighthawk/go-figure"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"

	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	_ "github.com/Caknoooo/go-gin-clean-starter/database/migrations"
	"github.com/Caknoooo/go-gin-clean-starter/docs"
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	alarmengine "github.com/Caknoooo/go-gin-clean-starter/modules/alarm_engine"
	mapsmodule "github.com/Caknoooo/go-gin-clean-starter/modules/maps"
	notificationevent "github.com/Caknoooo/go-gin-clean-starter/modules/notification_event"
	pos_handler "github.com/Caknoooo/go-gin-clean-starter/modules/position/grpc_handler"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_type"
	appversionmodule "github.com/Caknoooo/go-gin-clean-starter/modules/app_version"
	"github.com/Caknoooo/go-gin-clean-starter/modules/auth"
	authRepo "github.com/Caknoooo/go-gin-clean-starter/modules/auth/repository"
	"github.com/Caknoooo/go-gin-clean-starter/modules/backup"
	"github.com/Caknoooo/go-gin-clean-starter/modules/dashboard"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device"
	deviceinstallation "github.com/Caknoooo/go-gin-clean-starter/modules/device_installation"
	finemodule "github.com/Caknoooo/go-gin-clean-starter/modules/fine"
	"github.com/Caknoooo/go-gin-clean-starter/modules/geofence"
	"github.com/Caknoooo/go-gin-clean-starter/modules/group"
	"github.com/Caknoooo/go-gin-clean-starter/modules/health"
	lapmodule "github.com/Caknoooo/go-gin-clean-starter/modules/lap"
	logsocket "github.com/Caknoooo/go-gin-clean-starter/modules/log_socket"
	makemodule "github.com/Caknoooo/go-gin-clean-starter/modules/make"
	modelmodule "github.com/Caknoooo/go-gin-clean-starter/modules/model"
	notificationmodule "github.com/Caknoooo/go-gin-clean-starter/modules/notification"
	notificationcenter "github.com/Caknoooo/go-gin-clean-starter/modules/notification_center"
	notificationCenterService "github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/position"
	"github.com/Caknoooo/go-gin-clean-starter/modules/realtime"
	routemodule "github.com/Caknoooo/go-gin-clean-starter/modules/route"
	routefaremodule "github.com/Caknoooo/go-gin-clean-starter/modules/route_fare"
	tenantmodule "github.com/Caknoooo/go-gin-clean-starter/modules/tenant"
	tenantservice "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/user"
	vehiclemodule "github.com/Caknoooo/go-gin-clean-starter/modules/vehicle"
	vehicleroute "github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_route"
	auditmodule "github.com/Caknoooo/go-gin-clean-starter/modules/audit"
	colormodule "github.com/Caknoooo/go-gin-clean-starter/modules/color"
	userphoto "github.com/Caknoooo/go-gin-clean-starter/modules/user_photo"
	vehiclephoto "github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_photo"
	vehiclesubtype "github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_subtype"
	vehicletype "github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_type"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/logger"
	"github.com/Caknoooo/go-gin-clean-starter/providers"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/Caknoooo/go-gin-clean-starter/script"
	"gorm.io/gorm"

	devService "github.com/Caknoooo/go-gin-clean-starter/modules/device/service"
	lapservice "github.com/Caknoooo/go-gin-clean-starter/modules/lap/service"
	posService "github.com/Caknoooo/go-gin-clean-starter/modules/position/service"
	"github.com/Caknoooo/go-gin-clean-starter/providers/grpc_server"
	providerWS "github.com/Caknoooo/go-gin-clean-starter/providers/websocket"
)

// @title           RutaSegura API
// @version         0.1.2
// @description     API para gestionar motos
// @termsOfService  http://swagger.io/terms/

// @contact.name   API Support
// @contact.url    http://www.swagger.io/support
// @contact.email  mddx56@gmail.com

// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html

// @host      localhost:8888
// @BasePath  /

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization

func args(injector *do.Injector) bool {
	if len(os.Args) > 1 {
		flag := script.Commands(injector)
		return flag
	}

	return true
}

func run(server *gin.Engine) {
	server.Static("/assets", "./assets")
	server.StaticFile("/logs", "./logs.html")
	server.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	port := os.Getenv("GOLANG_PORT")
	if port == "" {
		port = "8888"
	}

	var serve string
	if os.Getenv("APP_ENV") == "localhost" {
		serve = "0.0.0.0:" + port
	} else {
		serve = ":" + port
	}

	myFigure := figure.NewColorFigure("Mddx56", "", "green", true)
	myFigure.Print()
	log.Println("\nSwagger UI is available at http://localhost:" + port + "/swagger/index.html")

	if err := server.Run(serve); err != nil {
		log.Fatalf("error running server: %v", err)
	}
}

func main() {
	var (
		injector = do.New()
	)

	if host := os.Getenv("APP_HOST"); host != "" {
		docs.SwaggerInfo.Host = host
	}

	providers.RegisterDependencies(injector)

	if !args(injector) {
		return
	}

	defer logger.Init("ruta-seg-api", logger.ResolveURL()).Stop()

	server := gin.Default()
	// Varios controllers pasan *gin.Context como context.Context: sin esto no
	// verían el tenant guardado en ctx.Request.Context().
	server.ContextWithFallback = true

	// Middleware de compresión JSON (GZIP) Optimización
	server.Use(gzip.Gzip(gzip.DefaultCompression, gzip.WithExcludedPaths([]string{"/api/realtime/ws", "/api/realtime/public/ws"})))

	server.Use(middlewares.CORSMiddleware())

	tenantService := do.MustInvoke[tenantservice.TenantService](injector)
	server.Use(middlewares.ResolveTenant(tenantService))

	// Register module routes
	health.RegisterRoutes(server, injector)
	tenantmodule.RegisterRoutes(server, injector)
	appversionmodule.RegisterRoutes(server, injector)
	user.RegisterRoutes(server, injector)
	auth.RegisterRoutes(server, injector)
	alarm_rule.RegisterRoutes(server, injector)
	notificationevent.RegisterRoutes(server, injector)
	alarm_type.RegisterRoutes(server, injector)
	device.RegisterRoutes(server, injector)
	makemodule.RegisterRoutes(server, injector)
	auditmodule.RegisterRoutes(server, injector)
	vehicletype.RegisterRoutes(server, injector)
	vehiclesubtype.RegisterRoutes(server, injector)
	colormodule.RegisterRoutes(server, injector)
	modelmodule.RegisterRoutes(server, injector)
	vehiclemodule.RegisterRoutes(server, injector)
	vehiclephoto.RegisterRoutes(server, injector)
	userphoto.RegisterRoutes(server, injector)
	geofence.RegisterRoutes(server, injector)
	routemodule.RegisterRoutes(server, injector)
	vehicleroute.RegisterRoutes(server, injector)
	routefaremodule.RegisterRoutes(server, injector)
	// notification se registra antes de fine: fine_service resuelve NotificationService
	// al construirse para avisar al dueño cuando se genera una multa (RF-12).
	notificationmodule.RegisterRoutes(server, injector)
	notificationcenter.RegisterRoutes(server, injector)
	finemodule.RegisterRoutes(server, injector)
	lapmodule.RegisterRoutes(server, injector)
	// position se registra después de fine/lap: su controller intenta resolver
	// LapService al construirse para enganchar el motor de reglas.
	position.RegisterRoutes(server, injector)
	deviceinstallation.RegisterRoutes(server, injector)
	logsocket.RegisterRoutes(server, injector)
	group.RegisterRoutes(server, injector)
	backup.RegisterRoutes(server, injector)
	dashboard.RegisterRoutes(server, injector)
	mapsmodule.RegisterRoutes(server, injector)
	iam.RegisterRoutes(server, injector)
	realtime.RegisterRoutes(server, injector)

	db, err := do.InvokeNamed[*gorm.DB](injector, constants.DB)
	if err == nil {
		go func() {
			repo := authRepo.NewRefreshTokenRepository(db)
			// Run immediately and then every 24 hours
			_ = repo.DeleteExpired(context.Background(), nil)
			ticker := time.NewTicker(24 * time.Hour)
			defer ticker.Stop()
			for range ticker.C {
				_ = repo.DeleteExpired(context.Background(), nil)
			}
		}()

		// Warm-up: carga device_last_positions desde Postgres a Redis al iniciar
		if redisSvc, redisErr := do.InvokeNamed[redisProvider.RedisService](injector, "Redis"); redisErr == nil {
			go func() {
				cache := redisProvider.NewDevicePositionCache(redisSvc)
				var rows []entities.DeviceLastPosition
				if err := db.Find(&rows).Error; err != nil {
					log.Printf("[pos-cache] warm-up error al leer device_last_positions: %v", err)
					return
				}
				ctx := context.Background()
				for _, row := range rows {
					_ = cache.SetNX(ctx, redisProvider.CachedPosition{
						IMEI:       row.IMEI,
						Latitude:   row.Latitude,
						Longitude:  row.Longitude,
						Speed:      row.Speed,
						Course:     row.Course,
						DeviceTime: row.DeviceTime,
						ServerTime: row.ServerTime,
						Attributes: row.Attributes,
					})
				}
				log.Printf("[pos-cache] warm-up completado: %d dispositivos cargados en Redis", len(rows))
			}()
		}
	}

	// ── INICIAR GRPC SERVER ──
	go func() {
		devSvc := do.MustInvoke[devService.DeviceService](injector)
		posSvc := do.MustInvoke[posService.PositionService](injector)
		wsSvc, _ := do.Invoke[providerWS.WebsocketService](injector)
		lapSvc, _ := do.Invoke[lapservice.LapService](injector)
		ownerResolver := do.MustInvoke[posService.DeviceOwnerResolver](injector)
		notificationCenter := do.MustInvoke[notificationCenterService.NotificationCenterService](injector)

		var alarms pos_handler.AlarmSubmitter
		if engine := alarmengine.Register(injector); engine != nil {
			alarms = engine
		}

		portGRPC := os.Getenv("GRPC_PORT")
		if portGRPC == "" {
			portGRPC = ":50051"
		} else {
			portGRPC = ":" + portGRPC
		}

		grpc_server.StartGRPCServer(devSvc, tenantService, notificationCenter, posSvc, wsSvc, lapSvc, ownerResolver, alarms, portGRPC)
	}()

	run(server)
}
