package main

import (
	"log"
	"net/http"
	"time"

	"radiosonde-release-service/internal/httpapi"
	"radiosonde-release-service/internal/memorystore"
	"radiosonde-release-service/internal/service"
)

func main() {
	store := memorystore.NewStore()
	svc := service.NewService(store, service.RealClock{})
	handler := httpapi.NewHandler(svc)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	server := &http.Server{
		Addr:         ":8080",
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  15 * time.Second,
	}

	log.Println("气象探空仪放行服务启动，监听 :8080")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("服务启动失败: %v", err)
	}
}
