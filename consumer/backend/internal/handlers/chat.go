package handlers

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"nitrotpm-backend/internal/models"

	"github.com/gin-gonic/gin"
)

type ChatHandler struct {
	vllmURL string
}

func NewChatHandler(vllmURL string) *ChatHandler {
	log.Printf("Initializing ChatHandler with vLLM URL: %s", vllmURL)
	return &ChatHandler{vllmURL: vllmURL}
}

func (h *ChatHandler) GetModels(c *gin.Context) {
	log.Printf("Fetching models from vLLM")
	resp, err := http.Get(fmt.Sprintf("%s/v1/models", h.vllmURL))
	if err != nil {
		log.Printf("Failed to connect to vLLM: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": fmt.Sprintf("Failed to connect to vLLM: %v", err)})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "vLLM service unavailable"})
		return
	}

	var data map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		log.Printf("Failed to parse vLLM response: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to parse response"})
		return
	}

	log.Printf("Successfully fetched models from vLLM")
	c.JSON(http.StatusOK, data)
}

func (h *ChatHandler) ChatStream(c *gin.Context) {
	var req models.ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("Invalid chat request: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	log.Printf("Starting chat stream for model: %s", req.Model)

	// vLLM uses OpenAI-compatible format
	vllmReq := map[string]interface{}{
		"model":    req.Model,
		"messages": req.Messages,
		"stream":   true,
	}

	if req.MaxTokens != nil {
		vllmReq["max_tokens"] = *req.MaxTokens
	}
	if req.Temperature != nil {
		vllmReq["temperature"] = *req.Temperature
	}

	reqBody, err := json.Marshal(vllmReq)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to marshal request"})
		return
	}

	resp, err := http.Post(fmt.Sprintf("%s/v1/chat/completions", h.vllmURL), "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		log.Printf("Failed to connect to vLLM for chat: %v", err)
		log.Printf("Request body: %s", string(reqBody))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": fmt.Sprintf("Failed to connect to vLLM: %v", err)})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		stringBody := string(body)
		log.Printf("vLLM returned error status: %d", resp.StatusCode)
		log.Printf("Response body: %s", stringBody)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": fmt.Sprintf("%s", stringBody)})
		return
	}

	log.Printf("Streaming chat response")
	// Set headers for streaming
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Content-Type", "text/event-stream")

	// Stream response (vLLM already returns OpenAI format)
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data: ") {
			continue
		}

		fmt.Fprintf(c.Writer, "%s\n\n", line)
		c.Writer.Flush()

		if strings.Contains(line, "[DONE]") {
			break
		}
	}
}

func (h *ChatHandler) Health(c *gin.Context) {
	log.Printf("Health check requested")
	resp, err := http.Get(fmt.Sprintf("%s/v1/models", h.vllmURL))
	if err != nil {
		log.Printf("Health check failed: vLLM disconnected")
		c.JSON(http.StatusOK, gin.H{"status": "unhealthy", "vllm": "disconnected"})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		log.Printf("Health check passed: vLLM connected")
		c.JSON(http.StatusOK, gin.H{"status": "healthy", "vllm": "connected"})
	} else {
		log.Printf("Health check failed: vLLM status %d", resp.StatusCode)
		c.JSON(http.StatusOK, gin.H{"status": "unhealthy", "vllm": "disconnected"})
	}
}

func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// func getNestedString(m map[string]interface{}, path string) string {
// 	parts := strings.Split(path, ".")
// 	current := m

// 	for i, part := range parts {
// 		if i == len(parts)-1 {
// 			if v, ok := current[part].(string); ok {
// 				return v
// 			}
// 			return ""
// 		}

// 		if next, ok := current[part].(map[string]interface{}); ok {
// 			current = next
// 		} else {
// 			return ""
// 		}
// 	}

// 	return ""
// }
