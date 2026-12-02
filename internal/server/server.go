package server

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/vulan1999/go-dag/internal/connection"
	"github.com/vulan1999/go-dag/internal/pipeline"
	"github.com/vulan1999/go-dag/web/assets"
)

type Server struct {
	httpServer *http.Server
}

func New(addr string, pipelineRepo pipeline.Repository, connectionRepo connection.Repository) *Server {
	readHeaderTimeout, _ := strconv.Atoi(GetEnvValue("READ_HEADER_TIMEOUT", "20"))
	writeTimeout, _ := strconv.Atoi(GetEnvValue("WRITE_TIMEOUT", "20"))

	if readHeaderTimeout <= 0 || writeTimeout <= 0 {
		log.Fatal("Invalid Read Header Timeout or Write Timeout, it must be a positive integer value and greater than 0")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /{$}", homeHandler)
	mux.Handle("GET "+assets.URLPrefix, http.StripPrefix(assets.URLPrefix, http.FileServer(http.Dir(assets.Dir))))

	// Pipeline API & UI group
	pipelineHandler := pipeline.NewHandler(pipelineRepo, connectionRepo)
	mux.HandleFunc("GET /pipelines", pipelineHandler.List)
	mux.HandleFunc("GET /pipelines/new", pipelineHandler.NewPage)
	mux.HandleFunc("POST /pipelines", pipelineHandler.Create)
	mux.HandleFunc("GET /pipelines/{id}", pipelineHandler.GetByID)
	mux.HandleFunc("PUT /pipelines/{id}", pipelineHandler.Update)
	mux.HandleFunc("DELETE /pipelines/{id}", pipelineHandler.Delete)
	mux.HandleFunc("GET /pipelines/{id}/dag", pipelineHandler.GetDAG)
	mux.HandleFunc("GET /stages/sql-columns", pipelineHandler.GetSQLColumns)
	mux.HandleFunc("GET /pipelines/{id}/stages/config-fields", pipelineHandler.GetStageConfigFields)
	mux.HandleFunc("GET /pipelines/{id}/stages/new", pipelineHandler.NewStageForm)
	mux.HandleFunc("POST /pipelines/{id}/nodes", pipelineHandler.AddNode)
	mux.HandleFunc("GET /pipelines/{id}/nodes/{nodeId}", pipelineHandler.GetNode)
	mux.HandleFunc("PUT /pipelines/{id}/nodes/{nodeId}", pipelineHandler.UpdateNode)
	mux.HandleFunc("DELETE /pipelines/{id}/nodes/{nodeId}", pipelineHandler.DeleteNode)
	mux.HandleFunc("POST /pipelines/{id}/edges", pipelineHandler.AddEdge)
	mux.HandleFunc("DELETE /pipelines/{id}/edges", pipelineHandler.DeleteEdge)

	// Saved connections UI group
	connectionHandler := connection.NewHandler(connectionRepo, func(ctx context.Context, id string) ([]string, error) {
		return pipeline.PipelinesUsingConnection(ctx, pipelineRepo, id)
	})
	mux.HandleFunc("GET /connections", connectionHandler.Page)
	mux.HandleFunc("GET /connections/new", connectionHandler.NewForm)
	mux.HandleFunc("GET /connections/fields", connectionHandler.Fields)
	mux.HandleFunc("POST /connections", connectionHandler.Create)
	mux.HandleFunc("GET /connections/{id}", connectionHandler.EditForm)
	mux.HandleFunc("PUT /connections/{id}", connectionHandler.Update)
	mux.HandleFunc("DELETE /connections/{id}", connectionHandler.Delete)

	return &Server{
		&http.Server{
			Addr:              addr,
			Handler:           RequestLogger(mux),
			ReadHeaderTimeout: time.Duration(readHeaderTimeout) * time.Second,
			WriteTimeout:      time.Duration(writeTimeout) * time.Second,
		},
	}
}

func (s *Server) Start() error {
	return s.httpServer.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}
