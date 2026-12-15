package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/auth"
	"github.com/nuonuo/nuonetdisk/internal/config"
	"github.com/nuonuo/nuonetdisk/internal/handler"
	"github.com/nuonuo/nuonetdisk/internal/middleware"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/internal/storage"
)

var Version = "dev" // overridden by -ldflags at build time

func main() {
	cfg := config.MustLoad()

	dbPool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer dbPool.Close()

	minioStorage, err := storage.NewMinioStorage(
		cfg.S3Endpoint,
		cfg.S3AccessKey,
		cfg.S3SecretKey,
		cfg.S3Bucket,
		cfg.S3UseSSL,
	)
	if err != nil {
		log.Fatalf("failed to create object storage client: %v", err)
	}

	runMigrations(dbPool)

	jwtService := auth.NewJWTService(cfg.JWTSecret, cfg.JWTAccessExpiry)
	refreshSvc := auth.NewRefreshTokenService()

	userRepo := repository.NewUserRepository(dbPool)
	fileRepo := repository.NewFileRepository(dbPool)
	folderRepo := repository.NewFolderRepository(dbPool)
	shareRepo := repository.NewShareRepository(dbPool)
	searchRepo := repository.NewSearchRepository(dbPool)
	refreshTokenRepo := repository.NewRefreshTokenRepository(dbPool)

	storageRepo := repository.NewStorageRepository(dbPool)
	activityRepo := repository.NewActivityRepository(dbPool)
	favoritesRepo := repository.NewFavoritesRepository(dbPool)
	recycleRepo := repository.NewRecycleBinRepository(dbPool)
	uploadRequestRepo := repository.NewUploadRequestRepository(dbPool)
	teamRepo := repository.NewTeamRepository(dbPool)
	tagRepo := repository.NewTagRepository(dbPool)
	smartFilterRepo := repository.NewSmartFilterRepository(dbPool)
	authService := service.NewAuthService(userRepo, refreshTokenRepo, jwtService, refreshSvc, cfg.JWTAccessExpiry, cfg.JWTRefreshExpiry, cfg.AdminEmail, cfg.AdminPassword)
	if err := authService.SeedAdmin(context.Background()); err != nil {
		log.Fatalf("failed to seed admin user: %v", err)
	}
	userService := service.NewUserService(userRepo, minioStorage, storageRepo, cfg.AdminEmail)
	fileService := service.NewFileService(fileRepo, folderRepo, minioStorage, cfg.MaxUploadSize, storageRepo)
	folderService := service.NewFolderService(folderRepo)
	shareService := service.NewShareService(shareRepo, fileRepo, folderRepo, minioStorage, cfg.JWTSecret, cfg.MaxShareTTL)
	searchService := service.NewSearchService(searchRepo, folderRepo)
	archiveService := service.NewArchiveService(fileRepo, folderRepo, minioStorage)
	recycleBinService := service.NewRecycleBinService(fileRepo, folderRepo, recycleRepo, storageRepo, minioStorage, cfg.RecycleBinExpiry)
	uploadRequestService := service.NewUploadRequestService(
		uploadRequestRepo, folderRepo, activityRepo, cfg.MaxUploadSize, cfg.MaxShareTTL,
	)
	tagService := service.NewTagService(tagRepo)
	smartFilterService := service.NewSmartFilterService(smartFilterRepo, tagRepo)
	teamService := service.NewTeamService(
		teamRepo, userRepo, fileRepo, folderRepo, searchRepo, fileService, folderService,
		recycleBinService, shareService, activityRepo,
	)
	webDAVService := service.NewWebDAVService(
		fileService, folderService, fileRepo, folderRepo, minioStorage, cfg.MaxUploadSize,
	)

	adminService := service.NewAdminService(userRepo, fileRepo, folderRepo, shareRepo, minioStorage, storageRepo, dbPool, cfg.AdminEmail)

	authHandler := handler.NewAuthHandler(authService)
	userHandler := handler.NewUserHandler(userService)
	fileHandler := handler.NewFileHandler(fileService, activityRepo)
	folderHandler := handler.NewFolderHandler(folderService)
	shareHandler := handler.NewShareHandler(shareService, archiveService, activityRepo)
	searchHandler := handler.NewSearchHandler(searchService)
	batchHandler := handler.NewBatchHandler(fileService, folderService, archiveService, activityRepo)
	recycleBinHandler := handler.NewRecycleBinHandler(recycleBinService)
	storageHandler := handler.NewStorageHandler(storageRepo)
	activityHandler := handler.NewActivityHandler(activityRepo, favoritesRepo, folderRepo)
	adminHandler := handler.NewAdminHandler(adminService)
	uploadRequestHandler := handler.NewUploadRequestHandler(uploadRequestService, fileService, activityRepo)
	mediaHandler := handler.NewMediaHandler(fileService)
	webDAVHandler := handler.NewWebDAVHandler(authService, webDAVService, cfg.MaxUploadSize)
	teamHandler := handler.NewTeamHandler(teamService, activityRepo)
	tagHandler := handler.NewTagHandler(tagService)
	smartFilterHandler := handler.NewSmartFilterHandler(smartFilterService)

	r := gin.New()
	middleware.Apply(r, jwtService, refreshTokenRepo, cfg.CORSAllowedOrigins, middleware.RateLimitConfig{
		IPRate:    float64(cfg.RateLimitGeneral),
		IPBurst:   cfg.RateLimitGeneral,
		UserRate:  float64(cfg.RateLimitGeneral) * 10,
		UserBurst: cfg.RateLimitGeneral * 10,
		AuthRate:  float64(cfg.RateLimitAuth),
		AuthBurst: cfg.RateLimitAuth,
	})

	api := r.Group("/api/v1")
	{
		auth := api.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
			auth.POST("/refresh", authHandler.Refresh)
			auth.POST("/logout", authHandler.Logout)
			auth.POST("/password", authHandler.ChangePassword)
			auth.GET("/sessions", authHandler.Sessions)
			auth.DELETE("/sessions", authHandler.RevokeAllSessions)
			auth.DELETE("/sessions/:sessionId", authHandler.RevokeSession)
		}

		user := api.Group("/user")
		{
			user.GET("/me", userHandler.GetMe)
			user.GET("/me/storage", storageHandler.MyUsage)
			user.PATCH("/me", userHandler.UpdateMe)
			user.POST("/me/avatar", userHandler.UpdateAvatar)
			user.GET("/me/avatar", userHandler.DownloadAvatar)
		}

		nonAdmin := api.Group("")
		nonAdmin.Use(middleware.RequireNonAdmin())
		{
			nonAdmin.GET("/activity", activityHandler.List)
			nonAdmin.GET("/recent", activityHandler.Recent)
			nonAdmin.GET("/media", mediaHandler.List)
			nonAdmin.GET("/storage/insights", storageHandler.Insights)
			tags := nonAdmin.Group("/tags")
			{
				tags.GET("", tagHandler.List)
				tags.POST("", tagHandler.Create)
				tags.PATCH("/:tagId", tagHandler.Update)
				tags.DELETE("/:tagId", tagHandler.Delete)
			}
			smartFilters := nonAdmin.Group("/smart-filters")
			{
				smartFilters.GET("", smartFilterHandler.List)
				smartFilters.POST("", smartFilterHandler.Create)
				smartFilters.PATCH("/:filterId", smartFilterHandler.Update)
				smartFilters.DELETE("/:filterId", smartFilterHandler.Delete)
			}
			nonAdmin.GET("/favorites", activityHandler.Favorites)
			nonAdmin.POST("/favorites/:resourceType/:resourceId", activityHandler.AddFavorite)
			nonAdmin.DELETE("/favorites/:resourceType/:resourceId", activityHandler.RemoveFavorite)
			uploadRequests := nonAdmin.Group("/requests")
			{
				uploadRequests.GET("", uploadRequestHandler.List)
				uploadRequests.POST("", uploadRequestHandler.Create)
				uploadRequests.DELETE("/:requestId", uploadRequestHandler.Revoke)
			}
			files := nonAdmin.Group("/files")
			{
				files.GET("", fileHandler.List)
				files.POST("", fileHandler.Upload)
				files.GET("/:fileId", fileHandler.GetByID)
				files.GET("/:fileId/versions", fileHandler.ListVersions)
				files.POST("/:fileId/versions", fileHandler.UploadVersion)
				files.GET("/:fileId/versions/:version/download", fileHandler.DownloadVersion)
				files.POST("/:fileId/versions/:version/restore", fileHandler.RestoreVersion)
				files.GET("/:fileId/download", fileHandler.Download)
				files.GET("/:fileId/preview", fileHandler.Preview)
				files.PATCH("/:fileId", fileHandler.Update)
				files.DELETE("/:fileId", fileHandler.Delete)
				files.GET("/:fileId/tags", tagHandler.FileTags)
				files.PUT("/:fileId/tags", tagHandler.SetFileTags)
			}

			folders := nonAdmin.Group("/folders")
			{
				folders.POST("", folderHandler.Create)
				folders.GET("", folderHandler.List)
				folders.GET("/resolve", folderHandler.ResolveByName)
				folders.GET("/resolve-by-path", folderHandler.ResolveByPath)
				folders.GET("/:folderId", folderHandler.GetByID)
				folders.GET("/:folderId/ancestors", folderHandler.GetAncestors)
				folders.PATCH("/:folderId", folderHandler.Update)
				folders.DELETE("/:folderId", folderHandler.Delete)
				folders.GET("/:folderId/tags", tagHandler.FolderTags)
				folders.PUT("/:folderId/tags", tagHandler.SetFolderTags)
			}

			shares := nonAdmin.Group("/shares")
			{
				shares.GET("", shareHandler.List)
				shares.POST("", shareHandler.Create)
				shares.DELETE("/:shareId", shareHandler.Revoke)
				shares.GET("/token/:token", shareHandler.AccessByToken)
				shares.POST("/token/:token/unlock", shareHandler.Unlock)
				shares.GET("/token/:token/files/:fileId/download", shareHandler.DownloadFile)
				shares.GET("/token/:token/files/:fileId/preview", shareHandler.PreviewFile)
				shares.GET("/token/:token/archive", shareHandler.ArchiveFolder)
			}

			search := nonAdmin.Group("/search")
			{
				search.GET("", searchHandler.Search)
			}

			batch := nonAdmin.Group("/batch")
			{
				batch.POST("/delete", batchHandler.Delete)
				batch.POST("/move", batchHandler.Move)
				batch.GET("/archive", batchHandler.Archive)
			}

			teamSpaces := nonAdmin.Group("/team-spaces")
			{
				teamSpaces.GET("", teamHandler.ListSpaces)
				teamSpaces.POST("", teamHandler.CreateSpace)
				teamSpaces.GET("/:spaceId", teamHandler.GetSpace)
				teamSpaces.PATCH("/:spaceId", teamHandler.UpdateSpace)
				teamSpaces.DELETE("/:spaceId", teamHandler.DeleteSpace)
				teamSpaces.GET("/:spaceId/members", teamHandler.ListMembers)
				teamSpaces.POST("/:spaceId/members", teamHandler.AddMember)
				teamSpaces.PATCH("/:spaceId/members/:userId", teamHandler.UpdateMember)
				teamSpaces.DELETE("/:spaceId/members/:userId", teamHandler.RemoveMember)
				teamSpaces.POST("/:spaceId/leave", teamHandler.Leave)
				teamSpaces.GET("/:spaceId/folders", teamHandler.ListFolders)
				teamSpaces.POST("/:spaceId/folders", teamHandler.CreateFolder)
				teamSpaces.PATCH("/:spaceId/folders/:folderId", teamHandler.UpdateFolder)
				teamSpaces.DELETE("/:spaceId/folders/:folderId", teamHandler.DeleteFolder)
				teamSpaces.GET("/:spaceId/folders/:folderId/permissions", teamHandler.GetFolderPermissions)
				teamSpaces.PATCH("/:spaceId/folders/:folderId/permissions", teamHandler.SetFolderPermissions)
				teamSpaces.GET("/:spaceId/files", teamHandler.ListFiles)
				teamSpaces.POST("/:spaceId/files", teamHandler.UploadFile)
				teamSpaces.GET("/:spaceId/files/:fileId", teamHandler.GetFile)
				teamSpaces.PATCH("/:spaceId/files/:fileId", teamHandler.UpdateFile)
				teamSpaces.DELETE("/:spaceId/files/:fileId", teamHandler.DeleteFile)
				teamSpaces.GET("/:spaceId/files/:fileId/download", teamHandler.DownloadFile)
				teamSpaces.GET("/:spaceId/files/:fileId/preview", teamHandler.PreviewFile)
				teamSpaces.GET("/:spaceId/files/:fileId/versions", teamHandler.ListVersions)
				teamSpaces.POST("/:spaceId/files/:fileId/versions", teamHandler.UploadVersion)
				teamSpaces.GET("/:spaceId/search", teamHandler.Search)
				teamSpaces.GET("/:spaceId/media", teamHandler.ListMedia)
				teamSpaces.GET("/:spaceId/storage", teamHandler.Storage)
				teamSpaces.GET("/:spaceId/recycle-bin/files", teamHandler.ListDeletedFiles)
				teamSpaces.GET("/:spaceId/recycle-bin/folders", teamHandler.ListDeletedFolders)
				teamSpaces.POST("/:spaceId/recycle-bin/restore/file/:fileId", teamHandler.RestoreFile)
				teamSpaces.POST("/:spaceId/recycle-bin/restore/folder/:folderId", teamHandler.RestoreFolder)
				teamSpaces.DELETE("/:spaceId/recycle-bin/file/:fileId", teamHandler.PurgeFile)
				teamSpaces.DELETE("/:spaceId/recycle-bin/folder/:folderId", teamHandler.PurgeFolder)
				teamSpaces.GET("/:spaceId/shares", teamHandler.ListShares)
				teamSpaces.POST("/:spaceId/shares", teamHandler.CreateShare)
				teamSpaces.DELETE("/:spaceId/shares/:shareId", teamHandler.RevokeShare)
				teamSpaces.GET("/:spaceId/files/:fileId/versions/:version/download", teamHandler.DownloadVersion)
				teamSpaces.POST("/:spaceId/files/:fileId/versions/:version/restore", teamHandler.RestoreVersion)
			}

			recycleBin := nonAdmin.Group("/recycle-bin")
			{
				recycleBin.GET("/files", recycleBinHandler.ListDeletedFiles)
				recycleBin.GET("/folders", recycleBinHandler.ListDeletedFolders)
				recycleBin.POST("/restore/file/:fileId", recycleBinHandler.RestoreFile)
				recycleBin.POST("/restore/folder/:folderId", recycleBinHandler.RestoreFolder)
				recycleBin.DELETE("/file/:fileId", recycleBinHandler.PermanentDeleteFile)
				recycleBin.DELETE("/folder/:folderId", recycleBinHandler.PermanentDeleteFolder)
			}
		}

		publicRequests := api.Group("/requests/token")
		{
			publicRequests.GET("/:token", uploadRequestHandler.Public)
			publicRequests.POST("/:token", uploadRequestHandler.Upload)
		}

		admin := api.Group("/admin")
		admin.Use(middleware.RequireAdmin())
		{
			admin.GET("/activity", activityHandler.AdminList)
			admin.GET("/users/:userId/storage", storageHandler.UserUsage)
			admin.PATCH("/users/:userId/storage", storageHandler.SetQuota)
			admin.GET("/dashboard", adminHandler.GetDashboard)
			admin.GET("/users", adminHandler.ListUsers)
			admin.GET("/users/:userId/avatar", adminHandler.GetUserAvatar)
			// Creating admin accounts is restricted to the super admin only.
			admin.POST("/users/register", middleware.RequireSuperAdmin(cfg.AdminEmail), adminHandler.RegisterAdmin)
		}
	}

	webDAVMethods := []string{
		"OPTIONS", "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE",
		"PROPFIND", "PROPPATCH", "MKCOL", "COPY", "MOVE", "LOCK", "UNLOCK",
	}
	for _, method := range webDAVMethods {
		r.Handle(method, "/webdav", webDAVHandler.Handle)
		r.Handle(method, "/webdav/*path", webDAVHandler.Handle)
	}

	cleanupSvc := service.NewCleanupService(recycleBinService, cfg.RecycleBinCleanupInterval)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go cleanupSvc.Start(ctx)

	srv := &http.Server{
		Addr:    ":" + cfg.ServerPort,
		Handler: r,
	}

	go func() {
		log.Printf("server starting on port %s", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("shutting down server...")
	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("server forced to shutdown: %v", err)
	}

	log.Println("server exited")
}

func runMigrations(pool *pgxpool.Pool) {
	log.Println("running database migrations...")

	migrationsDir := "migrations"
	if _, err := os.Stat("/migrations"); err == nil {
		migrationsDir = "/migrations"
	}

	if _, err := pool.Exec(context.Background(), `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename VARCHAR(255) PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		log.Fatalf("failed to create schema_migrations table: %v", err)
	}

	rows, err := pool.Query(context.Background(), "SELECT filename FROM schema_migrations ORDER BY filename")
	if err != nil {
		log.Fatalf("failed to query applied migrations: %v", err)
	}
	defer rows.Close()

	applied := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			log.Fatalf("failed to scan migration filename: %v", err)
		}
		applied[name] = true
	}

	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		log.Fatalf("failed to read migrations directory: %v", err)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".up.sql") {
			continue
		}
		if applied[entry.Name()] {
			continue
		}

		content, err := os.ReadFile(filepath.Join(migrationsDir, entry.Name()))
		if err != nil {
			log.Fatalf("failed to read migration %s: %v", entry.Name(), err)
		}

		tx, err := pool.Begin(context.Background())
		if err != nil {
			log.Fatalf("failed to begin transaction: %v", err)
		}

		if _, err := tx.Exec(context.Background(), string(content)); err != nil {
			_ = tx.Rollback(context.Background())
			log.Fatalf("failed to execute migration %s: %v", entry.Name(), err)
		}

		if _, err := tx.Exec(context.Background(),
			"INSERT INTO schema_migrations (filename) VALUES ($1)", entry.Name(),
		); err != nil {
			_ = tx.Rollback(context.Background())
			log.Fatalf("failed to record migration %s: %v", entry.Name(), err)
		}

		if err := tx.Commit(context.Background()); err != nil {
			log.Fatalf("failed to commit migration %s: %v", entry.Name(), err)
		}

		log.Printf("applied migration: %s", entry.Name())
	}

	log.Println("all migrations applied successfully")
}
