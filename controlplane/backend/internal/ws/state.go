package ws

import (
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type Client struct {
	Conn              *websocket.Conn
	Name              string
	AgentType         string
	LastPing          time.Time
	LastMsgSent       string
	LastMsgSentAt     time.Time
	LastMsgReceived   string
	LastMsgReceivedAt time.Time
	HeartbeatCount    int
	Validated         bool
	ConnectedAt       time.Time
}

type ConnectionInfo struct {
	Name              string    `json:"name"`
	AgentType         string    `json:"agent_type"`
	RemoteAddr        string    `json:"remote_addr"`
	LastPing          time.Time `json:"last_ping"`
	LastMsgSent       string    `json:"last_msg_sent"`
	LastMsgSentAt     time.Time `json:"last_msg_sent_at,omitempty"`
	LastMsgReceived   string    `json:"last_msg_received"`
	LastMsgReceivedAt time.Time `json:"last_msg_received_at,omitempty"`
	HeartbeatCount    int       `json:"heartbeat_count"`
	Validated         bool      `json:"validated"`
	Connected         bool      `json:"connected"`
	ConnectedAt       time.Time `json:"connected_at"`
	DisconnectedAt    time.Time `json:"disconnected_at,omitempty"`
}

type State struct {
	clients map[*websocket.Conn]*Client
	history []ConnectionInfo
	mu      sync.RWMutex
}

func NewState() *State {
	return &State{
		clients: make(map[*websocket.Conn]*Client),
		history: make([]ConnectionInfo, 0),
	}
}

func (s *State) AddClient(conn *websocket.Conn, name string) {
	s.mu.Lock()
	s.clients[conn] = &Client{
		Conn:        conn,
		Name:        name,
		LastPing:    time.Now(),
		ConnectedAt: time.Now(),
	}
	s.mu.Unlock()
}

func (s *State) RemoveClient(conn *websocket.Conn) {
	s.mu.Lock()
	if c, ok := s.clients[conn]; ok {
		s.history = append(s.history, ConnectionInfo{
			Name:              c.Name,
			AgentType:         c.AgentType,
			RemoteAddr:        c.Conn.RemoteAddr().String(),
			LastPing:          c.LastPing,
			LastMsgSent:       c.LastMsgSent,
			LastMsgSentAt:     c.LastMsgSentAt,
			LastMsgReceived:   c.LastMsgReceived,
			LastMsgReceivedAt: c.LastMsgReceivedAt,
			HeartbeatCount:    c.HeartbeatCount,
			Validated:         c.Validated,
			Connected:         false,
			ConnectedAt:       c.ConnectedAt,
			DisconnectedAt:    time.Now(),
		})
		delete(s.clients, conn)
	}
	s.mu.Unlock()
}

func (s *State) UpdateHeartbeat(conn *websocket.Conn) {
	s.mu.Lock()
	if c, ok := s.clients[conn]; ok {
		c.LastPing = time.Now()
		c.LastMsgReceived = "heartbeat"
		c.LastMsgReceivedAt = time.Now()
		c.HeartbeatCount++
	}
	s.mu.Unlock()
}

func (s *State) UpdateLastMsgReceived(conn *websocket.Conn, msg string) {
	s.mu.Lock()
	if c, ok := s.clients[conn]; ok {
		c.LastMsgReceived = msg
		c.LastMsgReceivedAt = time.Now()
	}
	s.mu.Unlock()
}

func (s *State) UpdateLastMsgSent(conn *websocket.Conn, msg string) {
	s.mu.Lock()
	if c, ok := s.clients[conn]; ok {
		c.LastMsgSent = msg
		c.LastMsgSentAt = time.Now()
	}
	s.mu.Unlock()
}

func (s *State) SetValidated(conn *websocket.Conn, valid bool) {
	s.mu.Lock()
	if c, ok := s.clients[conn]; ok {
		c.Validated = valid
	}
	s.mu.Unlock()
}

func (s *State) UpdateName(conn *websocket.Conn, name string) {
	s.mu.Lock()
	if c, ok := s.clients[conn]; ok {
		c.Name = name
	}
	s.mu.Unlock()
}

func (s *State) UpdateAgentType(conn *websocket.Conn, agentType string) {
	s.mu.Lock()
	if c, ok := s.clients[conn]; ok {
		c.AgentType = agentType
	}
	s.mu.Unlock()
}

func (s *State) Broadcast(msg Message) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, _ := json.Marshal(msg)
	for _, c := range s.clients {
		c.Conn.WriteMessage(websocket.TextMessage, data)
	}
}

func (s *State) SendShutdownByName(name, agentType string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.clients {
		if c.Name == name && c.AgentType == agentType {
			log.Printf("Sending Shutdown Request to Instance: %s Agent: %s", c.Name, c.AgentType)
			c.Conn.WriteJSON(Message{Type: Shutdown, Payload: "shutdown requested"})
			return true
		}
	}
	return false
}

func (s *State) SendShellCommand(name, command, agentType, requestID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.clients {
		if c.Name == name && c.AgentType == agentType {
			log.Printf("Sending CMD Request to Instance: %s Agent: %s CMD: %s", c.Name, c.AgentType, command)
			c.Conn.WriteJSON(Message{Type: ShellExec, Payload: command, RequestID: requestID})
			return true
		}
	}
	return false
}

func (s *State) GetConnections() []ConnectionInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]ConnectionInfo, 0, len(s.clients)+len(s.history))

	// Active connections
	for _, c := range s.clients {
		result = append(result, ConnectionInfo{
			Name:              c.Name,
			AgentType:         c.AgentType,
			RemoteAddr:        c.Conn.RemoteAddr().String(),
			LastPing:          c.LastPing,
			LastMsgSent:       c.LastMsgSent,
			LastMsgSentAt:     c.LastMsgSentAt,
			LastMsgReceived:   c.LastMsgReceived,
			LastMsgReceivedAt: c.LastMsgReceivedAt,
			HeartbeatCount:    c.HeartbeatCount,
			Validated:         c.Validated,
			Connected:         true,
			ConnectedAt:       c.ConnectedAt,
		})
	}

	// Historical connections
	result = append(result, s.history...)

	return result
}
