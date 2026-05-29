package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"llm-controlplane/internal/ws"
)

type corsHandler struct {
	h http.Handler
}

func (c *corsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}
	c.h.ServeHTTP(w, r)
}

func main() {
	state := ws.NewState()
	mux := http.NewServeMux()

	mux.HandleFunc("/ws", ws.HandleWS(state))
	mux.HandleFunc("/shutdown", ws.HandleShutdown(state))
	mux.HandleFunc("/connections", ws.HandleConnections(state))
	mux.HandleFunc("/terminate", ws.HandleTerminate(state))
	mux.HandleFunc("/shell", ws.HandleShellExec(state))

	port := getEnv("PORT", "8090")
	log.Printf("WebSocket server starting on :%s", port)
	log.Fatal(http.ListenAndServe(fmt.Sprintf(":%s", port), &corsHandler{h: mux}))
}

func getEnv(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}
