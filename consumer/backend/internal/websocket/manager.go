package websocket

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"nitrotpm-backend/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for development
	},
}

type Manager struct {
	connections map[string]*websocket.Conn
	mutex       sync.RWMutex
}

func NewManager() *Manager {
	return &Manager{
		connections: make(map[string]*websocket.Conn),
	}
}

func (m *Manager) HandleModelLoader(c *gin.Context) {
	clientID := c.Param("client_id")

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	m.mutex.Lock()
	m.connections[clientID] = conn
	m.mutex.Unlock()

	log.Printf("Model Loader WebSocket connected: %s", clientID)

	defer func() {
		m.mutex.Lock()
		delete(m.connections, clientID)
		m.mutex.Unlock()
		log.Printf("Model Loader WebSocket disconnected: %s", clientID)
	}()

	for {
		var msg map[string]interface{}
		err := conn.ReadJSON(&msg)
		if err != nil {
			log.Printf("WebSocket read error for %s: %v", clientID, err)
			break
		}

		msgType, ok := msg["type"].(string)
		if !ok {
			continue
		}

		log.Printf("Received Model Loader WebSocket message: %s from %s", msgType, clientID)

		switch msgType {
		case "ping":
			m.SendMessage(clientID, models.WebSocketMessage{
				Type: "pong",
			})
		case "load_model":
			m.SendMessage(clientID, models.WebSocketMessage{
				Type:    "ack",
				Message: "Load request received, starting processing...",
			})

			// Start async model loading
			go m.loadModelAsync(clientID, msg)
		}
	}
}

func (m *Manager) HandleModelOwner(c *gin.Context) {
	clientID := c.Param("client_id")

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	m.mutex.Lock()
	m.connections[clientID] = conn
	m.mutex.Unlock()

	log.Printf("Model Owner WebSocket connected: %s", clientID)

	defer func() {
		m.mutex.Lock()
		delete(m.connections, clientID)
		m.mutex.Unlock()
		log.Printf("Model Owner WebSocket disconnected: %s", clientID)
	}()

	for {
		var msg map[string]interface{}
		err := conn.ReadJSON(&msg)
		if err != nil {
			log.Printf("WebSocket read error for %s: %v", clientID, err)
			break
		}

		msgType, ok := msg["type"].(string)
		if !ok {
			continue
		}

		log.Printf("Received Model Owner WebSocket message: %s from %s", msgType, clientID)

		switch msgType {
		case "ping":
			m.SendMessage(clientID, models.WebSocketMessage{
				Type: "pong",
			})
		case "process_model":
			log.Printf("Starting model processing for %s", msg["model_name"])
			go m.processModelAsync(clientID, msg)
		}
	}
}

func (m *Manager) SendMessage(clientID string, message models.WebSocketMessage) error {
	m.mutex.RLock()
	conn, exists := m.connections[clientID]
	m.mutex.RUnlock()

	if !exists {
		log.Printf("Client %s not found in active connections", clientID)
		return nil
	}

	log.Printf("Sending WebSocket message to %s: %s", clientID, message.Type)
	return conn.WriteJSON(message)
}

func (m *Manager) loadModelAsync(clientID string, msg map[string]interface{}) {
	// Step 0: Download encrypted model
	m.SendMessage(clientID, models.WebSocketMessage{
		Type:    "step_start",
		Step:    0,
		Message: "Downloading encrypted model from S3...",
	})

	// Simulate progress
	for i := 0; i <= 100; i += 10 {
		m.SendMessage(clientID, models.WebSocketMessage{
			Type:     "progress",
			Step:     0,
			Progress: float64(i),
			Message:  fmt.Sprintf("Downloading: %d%%", i),
		})
		time.Sleep(100 * time.Millisecond)
	}

	m.SendMessage(clientID, models.WebSocketMessage{
		Type:    "step_complete",
		Step:    0,
		Message: "Download completed",
	})

	// Step 1: Decrypt model
	m.SendMessage(clientID, models.WebSocketMessage{
		Type:    "step_start",
		Step:    1,
		Message: "Starting decryption...",
	})

	// Sub-steps for decryption
	subSteps := []string{
		"Generating RSA key pair...",
		"Fetching TPM attestation document...",
		"KMS decrypt datakey with attestation...",
		"Decrypting model weights...",
	}

	for i, subStep := range subSteps {
		m.SendMessage(clientID, models.WebSocketMessage{
			Type:    "sub_step_start",
			Step:    1,
			SubStep: fmt.Sprintf("step_%d", i+1),
			Message: fmt.Sprintf("%d. %s", i+1, subStep),
		})

		time.Sleep(500 * time.Millisecond)

		m.SendMessage(clientID, models.WebSocketMessage{
			Type:    "sub_step_complete",
			Step:    1,
			SubStep: fmt.Sprintf("step_%d", i+1),
			Message: fmt.Sprintf("%d. %s ✓", i+1, strings.Replace(subStep, "...", "", 1)),
		})
	}

	m.SendMessage(clientID, models.WebSocketMessage{
		Type:    "step_complete",
		Step:    1,
		Message: "Decryption completed",
	})

	// Continue with remaining steps...
	m.SendMessage(clientID, models.WebSocketMessage{
		Type:    "complete",
		Message: "Model loaded successfully!",
		Result: map[string]interface{}{
			"status":         "success",
			"model_name":     msg["model_name"],
			"pcr15_extended": true,
		},
	})
}

func (m *Manager) processModelAsync(clientID string, msg map[string]interface{}) {
	steps := []string{
		"Starting model download from Hugging Face...",
		"Generating KMS data key...",
		"Encrypting model with AES-256-CBC...",
		"Creating S3 bucket...",
		"Securely deleting plaintext keys...",
		"Uploading to S3...",
	}

	for i, step := range steps {
		m.SendMessage(clientID, models.WebSocketMessage{
			Type:    "step_start",
			Step:    i,
			Message: step,
		})

		// Simulate work
		time.Sleep(1 * time.Second)

		m.SendMessage(clientID, models.WebSocketMessage{
			Type:   "step_complete",
			Step:   i,
			Result: map[string]interface{}{"status": "success"},
		})
	}

	m.SendMessage(clientID, models.WebSocketMessage{
		Type: "complete",
		Result: map[string]interface{}{
			"model_name": msg["model_name"],
			"bucket":     msg["bucket"],
			"s3_path":    fmt.Sprintf("s3://%s/%s/", msg["bucket"], msg["s3_path"]),
		},
	})
}
