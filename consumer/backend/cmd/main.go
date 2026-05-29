package main

import (
	"log"
	"os"

	"nitrotpm-backend/internal/handlers"
	"nitrotpm-backend/internal/websocket"
	"nitrotpm-backend/pkg/controlplane"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func main() {
	log.Println("Starting NitroTPM Backend Server")

	// Connect to controlplane
	cpURL := getEnv("CONTROLPLANE_WS_URL", "ws://controlplane.mymodel.any:8090/ws")
	cpClient := controlplane.NewClient(cpURL, func() {
		log.Println("Unable to connect to controlplane shutting down")
		os.Exit(0)
	})
	if err := cpClient.Connect(); err != nil {
		log.Fatalf("Cannot start without controlplane connection: %v", err)
	}
	defer cpClient.Close()
	log.Println("Connected to controlplane")

	// Create handlers
	vllmURL := getEnv("VLLM_BASE_URL", "http://localhost:8000")
	log.Printf("Using vLLM URL: %s", vllmURL)
	chatHandler := handlers.NewChatHandler(vllmURL)
	tpmHandler := handlers.NewTPMHandler()
	ec2Handler := handlers.NewEC2MetadataHandler()

	// Create WebSocket manager
	wsManager := websocket.NewManager()

	// Setup Gin router
	log.Println("Setting up HTTP router and middleware")
	r := gin.Default()
	r.Use(cors.Default())

	// CORS middleware
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"*"},
		AllowCredentials: false,
	}))

	// No-cache middleware
	r.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
		c.Header("Pragma", "no-cache")
		c.Header("Expires", "0")
		c.Next()
	})

	// Chat endpoints
	log.Println("Registering chat endpoints")
	r.GET("/models", chatHandler.GetModels)
	r.POST("/v1/chat/completions", chatHandler.ChatStream)
	r.POST("/chat/stream", chatHandler.ChatStream)
	r.GET("/health", chatHandler.Health)

	// TPM endpoints
	log.Println("Registering TPM endpoints")
	r.GET("/tee/environment", tpmHandler.GetTEEEnvironment)
	r.GET("/tee/gpu", tpmHandler.GetGPUInfo)
	r.GET("/attestation", tpmHandler.GetAttestation)

	// EC2 metadata endpoint
	r.GET("/ec2/metadata", ec2Handler.GetEC2Metadata)

	// S3 endpoints (simplified)
	r.GET("/s3/list/:bucket_name", func(c *gin.Context) {
		c.JSON(200, gin.H{"message": "S3 endpoints not implemented yet"})
	})

	// WebSocket endpoints
	log.Println("Registering WebSocket endpoints")
	r.GET("/ws/model-loader/:client_id", wsManager.HandleModelLoader)
	r.GET("/ws/model-owner/:client_id", wsManager.HandleModelOwner)
	r.GET("/ws/cmd", wsManager.HandleTerminal)

	// Start server
	port := getEnv("BACKEND_PORT", "8080")
	log.Printf("Starting server on port %s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
