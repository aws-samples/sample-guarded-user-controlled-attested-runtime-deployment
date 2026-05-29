package controlplane

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os/exec"
	"time"

	"nitrotpm-backend/internal/tpm"

	"github.com/gorilla/websocket"
)

type MessageType string

const (
	Heartbeat          MessageType = "heartbeat"
	Shutdown           MessageType = "shutdown"
	Attestation        MessageType = "attestation"
	RequestAttestation MessageType = "request_attestation"
	Register           MessageType = "register"
	ShellExec          MessageType = "shell_exec"
	ShellResult        MessageType = "shell_result"
)

type Message struct {
	Type      MessageType `json:"type"`
	Payload   string      `json:"payload,omitempty"`
	AgentType string      `json:"agent_type,omitempty"`
	RequestID string      `json:"request_id,omitempty"`
}

type Client struct {
	conn       *websocket.Conn
	url        string
	name       string
	OnShutdown func()
	done       chan struct{}
}

func NewClient(url string, onShutdown func()) *Client {
	name := getEC2InstanceID()
	return &Client{url: url, name: name, OnShutdown: onShutdown, done: make(chan struct{})}
}

func getEC2InstanceID() string {
	client := &http.Client{Timeout: 2 * time.Second}

	// Get IMDSv2 token
	req, _ := http.NewRequest("PUT", "http://169.254.169.254/latest/api/token", nil)
	req.Header.Set("X-aws-ec2-metadata-token-ttl-seconds", "21600")
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("Failed to get IMDS token: %v", err)
		return "unknown"
	}
	defer resp.Body.Close()
	token, _ := io.ReadAll(resp.Body)

	// Get instance ID
	req, _ = http.NewRequest("GET", "http://169.254.169.254/latest/meta-data/instance-id", nil)
	req.Header.Set("X-aws-ec2-metadata-token", string(token))
	resp, err = client.Do(req)
	if err != nil {
		log.Printf("Failed to get instance ID: %v", err)
		return "unknown"
	}
	defer resp.Body.Close()
	instanceID, _ := io.ReadAll(resp.Body)
	return string(instanceID)
}

func (c *Client) Connect() error {
	conn, _, err := websocket.DefaultDialer.Dial(c.url, nil)
	if err != nil {
		log.Println("Failed to connect to controlplane at startup")
		return err
	}
	c.conn = conn

	// Send registration with instance ID and agent type
	if err := c.conn.WriteJSON(Message{Type: Register, Payload: c.name, AgentType: "EdgeAgent"}); err != nil {
		log.Printf("Failed to send registration: %v", err)
	}

	go c.readLoop()
	go c.heartbeatLoop()
	return nil
}

func (c *Client) sendAttestation() error {
	tpmClient := tpm.NewClient("/dev/tpm0")
	docBytes, err := tpmClient.GetAttestationDocument(nil, nil, nil)
	if err != nil {
		return err
	}
	return c.conn.WriteJSON(Message{
		Type:    Attestation,
		Payload: base64.StdEncoding.EncodeToString(docBytes),
	})
}

func (c *Client) reconnect() bool {
	backoff := []int{1, 2, 4, 8, 16, 30} // seconds
	for i, wait := range backoff {
		time.Sleep(time.Duration(wait) * time.Second)
		conn, _, err := websocket.DefaultDialer.Dial(c.url, nil)
		if err == nil {
			c.conn = conn
			c.done = make(chan struct{})
			if err := c.conn.WriteJSON(Message{Type: Register, Payload: c.name, AgentType: "EdgeAgent"}); err != nil {
				log.Printf("Failed to send registration on reconnect: %v", err)
			}
			go c.heartbeatLoop()
			go c.readLoop()
			return true
		}
		log.Printf("reconnect attempt %d/%d failed: %v", i+1, len(backoff), err)
	}
	return false
}

func (c *Client) readLoop() {
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			log.Println("controlplane read error:", err)
			close(c.done)
			if !c.reconnect() {
				if c.OnShutdown != nil {
					c.OnShutdown()
				}
				return
			}
			continue
		}

		var msg Message
		if json.Unmarshal(data, &msg) != nil {
			continue
		}

		if msg.Type == Shutdown && c.OnShutdown != nil {
			c.OnShutdown()
		}
		if msg.Type == RequestAttestation {
			if err := c.sendAttestation(); err != nil {
				log.Printf("Failed to send attestation on request: %v", err)
			}
		}
		if msg.Type == ShellExec {
			go c.executeShell(msg.Payload, msg.RequestID)
		}
	}
}

func (c *Client) executeShell(command, requestID string) {
	cmd := exec.Command("sh", "-c", command)
	output, err := cmd.CombinedOutput()
	result := string(output)
	if err != nil {
		result += "\nError: " + err.Error()
	}
	if err := c.conn.WriteJSON(Message{Type: ShellResult, Payload: result, RequestID: requestID}); err != nil {
		log.Printf("Failed to send shell result: %v", err)
	}
}

func (c *Client) heartbeatLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := c.conn.WriteJSON(Message{Type: Heartbeat}); err != nil {
				log.Println("heartbeat error:", err)
				return
			}
		case <-c.done:
			return
		}
	}
}

func (c *Client) Close() {
	if c.conn != nil {
		c.conn.Close()
	}
}
