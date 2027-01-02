package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/config"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/handler"
	"github.com/tonycody/ikuai-guardian/backend/internal/middleware"
	"github.com/tonycody/ikuai-guardian/backend/internal/repository"
	"github.com/tonycody/ikuai-guardian/backend/internal/scheduler"
	"github.com/tonycody/ikuai-guardian/backend/web"
)

var version = "0.1.4"

func main() {
	cfg := config.Load(version)
	if cfg.LogLevel != "debug" {
		gin.SetMode(gin.ReleaseMode)
	}

	db, err := repository.Open(cfg)
	if err != nil {
		log.Fatalf("init database failed: %v", err)
	}

	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	watchRestEngine := scheduler.NewWatchRestEngine(db, cfg.SecretKey, 15*time.Second)
	holidaySyncer := scheduler.NewHolidaySyncer(db, watchRestEngine)

	healthH := handler.NewHealthHandler(cfg)
	setupH := handler.NewSetupHandler(db, cfg)
	authH := handler.NewAuthHandler(db, cfg)
	routerH := handler.NewRouterHandler(db, cfg, watchRestEngine)
	deviceH := handler.NewDeviceHandler(db, cfg, watchRestEngine)
	policyH := handler.NewPolicyHandler(db, cfg, watchRestEngine)
	holidayH := handler.NewHolidayHandler(db, holidaySyncer, watchRestEngine)
	activityH := handler.NewActivityHandler(db)
	versionH := handler.NewVersionHandler(cfg)
	haH := handler.NewHomeAssistantHandler(db, cfg)

	api := r.Group("/api/v1")
	{
		api.GET("/health", healthH.Check)
		api.GET("/setup/status", setupH.Status)
		api.POST("/setup/init", setupH.Init)
		api.POST("/auth/login", authH.Login)

		protected := api.Group("")
		protected.Use(middleware.AuthRequired(cfg.SecretKey))
		{
			protected.GET("/auth/me", authH.Me)
			protected.POST("/auth/logout", authH.Logout)
			protected.GET("/system/version-check", versionH.Check)

			// 路由 + 设备维度：受控设备与规则管理
			protected.GET("/devices", deviceH.List)
			protected.GET("/devices/:id/policies", policyH.ListByDevice)
			protected.GET("/holidays", holidayH.List)
			protected.GET("/activities", activityH.List)
			protected.GET("/integrations/homeassistant", haH.GetConfig)

			operator := protected.Group("")
			operator.Use(middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleParent))
			{
				operator.GET("/routers/:id/discover-clients", deviceH.DiscoverClients)
				operator.POST("/devices", deviceH.Create)
				operator.PUT("/devices/:id", deviceH.Update)
				operator.PATCH("/devices/:id/toggle", deviceH.Toggle)
				operator.PATCH("/devices/:id/manual-mode", deviceH.SetManualMode)
				operator.DELETE("/devices/:id", deviceH.Delete)

				operator.POST("/devices/:id/policies", policyH.CreateForDevice)
				operator.PUT("/devices/:id/policies/:policyId", policyH.Update)
				operator.PATCH("/devices/:id/policies/:policyId/toggle", policyH.Toggle)
				operator.POST("/devices/:id/policies/:policyId/sync", policyH.Sync)
				operator.POST("/devices/:id/policies/:policyId/reset-state", policyH.ResetWatchRestState)
				operator.DELETE("/devices/:id/policies/:policyId", policyH.Delete)

				operator.POST("/holidays", holidayH.Upsert)
				operator.POST("/holidays/sync", holidayH.Sync)
				operator.DELETE("/holidays/:id", holidayH.Delete)

				operator.GET("/integrations/homeassistant/speakers", haH.ListSpeakers)
				operator.POST("/integrations/homeassistant/test-speak", haH.TestSpeak)
			}

			// 多路由器管理（仅超管可增删改与测试）
			protected.GET("/routers", routerH.List)
			admin := protected.Group("")
			admin.Use(middleware.RequireRoles(domain.RoleSuperAdmin))
			{
				admin.POST("/routers", routerH.Create)
				admin.PUT("/routers/:id", routerH.Update)
				admin.DELETE("/routers/:id", routerH.Delete)
				admin.POST("/routers/:id/default", routerH.SetDefault)
				admin.POST("/routers/:id/test", routerH.TestConnection)
				admin.DELETE("/activities", activityH.Prune)

				admin.PUT("/integrations/homeassistant", haH.UpdateConfig)
				admin.POST("/integrations/homeassistant/test", haH.TestConnection)
			}
		}
	}

	// 内嵌前端 SPA 静态资源托管
	web.RegisterSPA(r)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// 启动观影/使用-休息循环调度引擎（每 15 秒评估并驱动爱快 4.0 规则）
	go watchRestEngine.Start(ctx)
	// 启动中国法定节假日与调休定期自动同步（启动检查 + 每 24 小时同步）
	go holidaySyncer.Start(ctx)

	go func() {
		log.Printf("ikuai-guardian (%s) listening on %s", cfg.Version, cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down ikuai-guardian...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
