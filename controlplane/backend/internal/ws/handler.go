package ws

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"llm-controlplane/internal/attestation"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

type ShellResultStore struct {
	results map[string]chan string
	mu      sync.RWMutex
}

var shellResults = &ShellResultStore{results: make(map[string]chan string)}

func (s *ShellResultStore) Create(id string) chan string {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan string, 1)
	s.results[id] = ch
	return ch
}

func (s *ShellResultStore) Send(id, result string) {
	s.mu.RLock()
	ch, ok := s.results[id]
	s.mu.RUnlock()
	if ok {
		select {
		case ch <- result:
		default:
		}
	}
}

func (s *ShellResultStore) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.results, id)
}

func HandleWS(state *State) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Println("upgrade error:", err)
			return
		}
		defer conn.Close()

		log.Printf("WebSocket connection established from %s", conn.RemoteAddr())
		name := conn.RemoteAddr().String()
		state.AddClient(conn, name) // temporary name until register
		defer state.RemoveClient(conn)

		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				break
			}

			var msg Message
			if json.Unmarshal(data, &msg) != nil {
				continue
			}

			log.Printf("[%s] recv: %s", name, msg.Type)

			switch msg.Type {
			case Register:
				state.UpdateLastMsgReceived(conn, "register")
				if msg.Payload == "unknown" {
					log.Printf("[%s] send: shutdown (unknown instance ID)", name)
					conn.WriteJSON(Message{Type: Shutdown, Payload: "unknown instance ID"})
					state.UpdateLastMsgSent(conn, "shutdown")
					return
				}
				if msg.AgentType == "" {
					log.Printf("[%s] send: shutdown (missing agent_type)", name)
					conn.WriteJSON(Message{Type: Shutdown, Payload: "agent_type required"})
					state.UpdateLastMsgSent(conn, "shutdown")
					return
				}
				name = msg.Payload
				state.UpdateName(conn, name)
				state.UpdateAgentType(conn, msg.AgentType)
				log.Printf("[%s] send: request_attestation", name)
				conn.WriteJSON(Message{Type: RequestAttestation})
				state.UpdateLastMsgSent(conn, "request_attestation")
			case Heartbeat:
				state.UpdateHeartbeat(conn)
				log.Printf("[%s] send: heartbeat_ack", name)
				conn.WriteJSON(Message{Type: Heartbeat, Payload: "ack"})
				state.UpdateLastMsgSent(conn, "heartbeat_ack")
			case Attestation:
				state.UpdateLastMsgReceived(conn, "attestation")
				if err := attestation.Validate(msg.Payload); err != nil {
					log.Printf("[%s] send: error (attestation failed: %v)", name, err)
					// conn.WriteJSON(Message{Type: Error, Payload: "attestation validation failed"})
					conn.WriteJSON(Message{Type: Shutdown, Payload: "agent_type required"})
					state.UpdateLastMsgSent(conn, "error")
				} else {
					log.Printf("[%s] send: ack (attestation valid)", name)
					state.SetValidated(conn, true)
					conn.WriteJSON(Message{Type: Ack, Payload: "attestation valid"})
					state.UpdateLastMsgSent(conn, "ack")
				}
			case ShellResult:
				state.UpdateLastMsgReceived(conn, "shell_result")
				log.Printf("[%s] recv: shell_result for %s", name, msg.RequestID)
				shellResults.Send(msg.RequestID, msg.Payload)
			}
		}
	}
}

func HandleShutdown(state *State) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		state.Broadcast(Message{Type: Shutdown, Payload: "shutdown"})
		w.WriteHeader(http.StatusOK)
	}
}

func HandleConnections(state *State) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(state.GetConnections())
	}
}

func HandleTerminate(state *State) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			InstanceID string `json:"instance_id"`
			AgentType  string `json:"agent_type"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.InstanceID == "" || req.AgentType == "" {
			http.Error(w, "instance_id and agent_type required", http.StatusBadRequest)
			return
		}
		if state.SendShutdownByName(req.InstanceID, req.AgentType) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("shutdown sent"))
		} else {
			http.Error(w, "missing connection", http.StatusNotFound)
		}
	}
}

func HandleShellExec(state *State) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			InstanceID string `json:"instance_id"`
			AgentType  string `json:"agent_type"`
			Command    string `json:"command"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.InstanceID == "" || req.Command == "" {
			http.Error(w, "instance_id and command required", http.StatusBadRequest)
			return
		}
		requestID := fmt.Sprintf("%d", time.Now().UnixNano())
		log.Printf("Sending shell command to %s-%s: %s", req.InstanceID, req.AgentType, req.Command)
		resultCh := shellResults.Create(requestID)
		defer shellResults.Delete(requestID)

		if !state.SendShellCommand(req.InstanceID, req.Command, req.AgentType, requestID) {
			http.Error(w, "instance not found", http.StatusNotFound)
			return
		}

		select {
		case result := <-resultCh:
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"output": result})
		case <-time.After(30 * time.Second):
			http.Error(w, "timeout waiting for result", http.StatusGatewayTimeout)
		}
	}
}
