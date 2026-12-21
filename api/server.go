package main

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/handlers"
	"github.com/gorilla/mux"

	"github.com/joho/godotenv"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/database/backup"
	"github.com/photoview/photoview/api/dataloader"
	"github.com/photoview/photoview/api/dsphoto"
	"github.com/photoview/photoview/api/graphql/auth"
	graphql_endpoint "github.com/photoview/photoview/api/graphql/endpoint"
	"github.com/photoview/photoview/api/maintenance"
	"github.com/photoview/photoview/api/routes"
	"github.com/photoview/photoview/api/scanner/externaltools/exif"
	"github.com/photoview/photoview/api/scanner/face_detection"
	"github.com/photoview/photoview/api/scanner/media_encoding/executable_worker"
	"github.com/photoview/photoview/api/scanner/periodic_scanner"
	"github.com/photoview/photoview/api/scanner/scanner_queue"
	"github.com/photoview/photoview/api/server"
	"github.com/photoview/photoview/api/utils"

	"github.com/99designs/gqlgen/graphql/playground"
	"gorm.io/gorm"
)

func main() {
	log.Println("Starting Awesome Memories...")

	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found. If Awesome Memories runs in Docker, this is expected and correct.")
	}

	terminateWorkers := executable_worker.Initialize()
	defer terminateWorkers()

	devMode := utils.DevelopmentMode()

	db, err := database.SetupDatabase()
	if err != nil {
		log.Panicf("Could not connect to database: %s\n", err)
	}

	// Migrate database
	if err := database.MigrateDatabase(db); err != nil {
		log.Panicf("Could not migrate database: %s\n", err)
	}

	exifCleanup, err := exif.Initialize()
	if err != nil {
		log.Panicf("Could not initialize exif parser: %s", err)
	}
	defer exifCleanup()

	if err := scanner_queue.InitializeScannerQueue(db); err != nil {
		log.Panicf("Could not initialize scanner queue: %s\n", err)
	}

	if err := periodic_scanner.InitializePeriodicScanner(db); err != nil {
		log.Panicf("Could not initialize periodic scanner: %s", err)
	}

	if err := face_detection.InitializeFaceDetector(db); err != nil {
		log.Panicf("Could not initialize face detector: %s\n", err)
	}

	apiListenURL := utils.ApiListenUrl()
	rootRouter := newAPIRouter(db, devMode, apiListenURL)

	shouldServeUI := utils.ShouldServeUI()

	if shouldServeUI {
		spa, err := routes.NewSpaHandler(utils.UIPath(), "index.html")
		if err != nil {
			log.Panicf("Could not configure UI handler: %s", err)
		}
		rootRouter.PathPrefix("/").Handler(spa)
	}

	if devMode {
		log.Printf("🚀 Graphql playground ready at %s\n", apiListenURL.JoinPath("/").String())
	} else {
		log.Printf("Awesome Memories API endpoint listening at %s\n", apiListenURL.String())

		apiEndpoint := utils.ApiEndpointUrl()
		log.Printf("Awesome Memories API public endpoint ready at %s\n", apiEndpoint.String())

		logUIendpointURL()

		if !shouldServeUI {
			log.Printf("Notice: UI is not served by the API (%s=0)", utils.EnvServeUI.GetName())
		}
	}

	srv := &http.Server{
		Addr:    apiListenURL.Host,
		Handler: rootRouter,
	}

	setupGracefulShutdown(srv)

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Panicf("HTTP server failed: %s", err)
	}
}

func newAPIRouter(db *gorm.DB, devMode bool, apiListenURL *url.URL) *mux.Router {
	gate := maintenance.NewGate()
	service := backup.NewService(db, backup.BackupDirFromEnv())
	coordinator := server.NewRestoreCoordinator(gate)
	return newAPIRouterWithBackup(db, devMode, apiListenURL, gate, service, coordinator)
}

func newAPIRouterWithBackup(db *gorm.DB, devMode bool, apiListenURL *url.URL, gate *maintenance.Gate, service *backup.Service, coordinator backup.RestoreCoordinator) *mux.Router {
	rootRouter := mux.NewRouter()
	rootRouter.Use(dataloader.Middleware(db))
	rootRouter.Use(server.CORSMiddleware(devMode))
	rootRouter.Use(server.LoggingMiddleware)
	rootRouter.Use(server.MaintenanceMiddleware(gate, apiListenURL.Path))
	rootRouter.Use(dsPhotoAuthBypass(db))

	endpointRouter := rootRouter.PathPrefix(apiListenURL.Path).Subrouter()

	if devMode {
		endpointRouter.Handle("/", playground.Handler("GraphQL playground", path.Join(apiListenURL.Path, "graphql")))
	} else {
		endpointRouter.HandleFunc("/", func(w http.ResponseWriter, req *http.Request) {
			w.Write([]byte("Awesome Memories API endpoint"))
		})
	}

	endpointRouter.Handle("/graphql", handlers.CompressHandler(graphql_endpoint.GraphqlEndpoint(db, gate)))

	photoRouter := endpointRouter.PathPrefix("/photo").Subrouter()
	routes.RegisterPhotoRoutes(db, photoRouter)

	videoRouter := endpointRouter.PathPrefix("/video").Subrouter()
	routes.RegisterVideoRoutes(db, videoRouter)

	downloadsRouter := endpointRouter.PathPrefix("/download").Subrouter()
	routes.RegisterDownloadRoutes(db, downloadsRouter)

	routes.NewDatabaseBackupHandler(service, coordinator).Register(endpointRouter)

	rootRouter.PathPrefix("/photo/webapi/").Handler(
		http.StripPrefix("/photo/webapi", dsphoto.NewHandler(db)),
	)

	return rootRouter
}

func dsPhotoAuthBypass(db *gorm.DB) mux.MiddlewareFunc {
	authed := auth.Middleware(db)
	return func(next http.Handler) http.Handler {
		withAuth := authed(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/photo/webapi/") {
				next.ServeHTTP(w, r)
				return
			}
			withAuth.ServeHTTP(w, r)
		})
	}
}

func setupGracefulShutdown(svr *http.Server) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-c
		log.Println("Shutting down Awesome Memories...")
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute) // Wait for 1m to shutdown
		defer cancel()

		// Shutdown scanners in correct order
		periodic_scanner.ShutdownPeriodicScanner()
		scanner_queue.CloseScannerQueue()

		if err := svr.Shutdown(ctx); err != nil {
			log.Printf("Server shutdown error: %s", err)
		} else {
			log.Println("Shutdown complete")
		}
	}()
}

func logUIendpointURL() {
	if uiEndpoints := utils.UiEndpointUrls(); len(uiEndpoints) > 0 {
		log.Printf("Awesome Memories UI public endpoint(s) ready at: %q\n", uiEndpoints)
	} else {
		log.Println("Awesome Memories UI public endpoint ready at /")
	}
}
