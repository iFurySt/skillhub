package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ifuryst/skillhub/internal/cache"
	"github.com/ifuryst/skillhub/internal/config"
	"github.com/ifuryst/skillhub/internal/database"
	"github.com/ifuryst/skillhub/internal/httpapi"
	"github.com/ifuryst/skillhub/internal/service"
	"github.com/ifuryst/skillhub/internal/storage"
	"github.com/ifuryst/skillhub/internal/store"
	"github.com/ifuryst/skillhub/internal/version"
	"go.uber.org/zap"
)

func main() {
	logger, _ := zap.NewProduction()
	defer logger.Sync()

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("load config", zap.Error(err))
	}

	db, err := database.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		logger.Fatal("open database", zap.Error(err))
	}
	sqlDB, err := db.DB()
	if err != nil {
		logger.Fatal("open sql database", zap.Error(err))
	}

	var cacheStore cache.Cache = cache.NewNopCache()
	if cfg.RedisEnabled {
		redisCache, err := cache.NewRedisCache(cfg)
		if err != nil {
			logger.Fatal("open redis", zap.Error(err))
		}
		cacheStore = redisCache
		defer cacheStore.Close()
	}

	var storageStore storage.Storage
	if cfg.StorageEnabled {
		minioStore, err := storage.NewMinIOStorage(cfg)
		if err != nil {
			logger.Fatal("open storage", zap.Error(err))
		}
		storageStore = minioStore
		defer storageStore.Close()
	}

	router, err := httpapi.NewRouter(service.NewSkillService(
		store.NewSkillStore(db),
		cacheStore,
		storageStore,
		sqlDB,
		cfg.PublicBaseURL,
		time.Duration(cfg.RedisTTLSeconds)*time.Second,
	), httpapi.AuthConfig{
		Enabled:     cfg.AuthEnabled,
		ReadTokens:  append([]string(nil), cfg.AuthReadTokens...),
		WriteTokens: append([]string(nil), cfg.AuthWriteTokens...),
	})
	if err != nil {
		logger.Fatal("build router", zap.Error(err))
	}

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info("starting skillhub server",
		zap.String("addr", cfg.HTTPAddr),
		zap.String("driver", cfg.DBDriver),
		zap.Bool("redis_enabled", cfg.RedisEnabled),
		zap.String("redis_mode", cfg.RedisMode),
		zap.Bool("storage_enabled", cfg.StorageEnabled),
		zap.String("version", version.Version),
	)

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("listen", zap.Error(err))
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown failed", zap.Error(err))
	}
}
