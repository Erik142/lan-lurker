package web

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/sirupsen/logrus"
)

// SSEBroker is responsible for managing client connections and broadcasting events.
type SSEBroker struct {
	clients        map[chan []byte]bool
	newClients     chan chan []byte
	defunctClients chan chan []byte
	messages       chan []byte
}

// NewSSEBroker creates a new SSEBroker.
func NewSSEBroker() *SSEBroker {
	return &SSEBroker{
		clients:        make(map[chan []byte]bool),
		newClients:     make(chan (chan []byte)),
		defunctClients: make(chan (chan []byte)),
		messages:       make(chan []byte),
	}
}

// Run starts the broker's event loop.
func (b *SSEBroker) Run() {
	for {
		select {
		case s := <-b.newClients:
			b.clients[s] = true
			logrus.Info("SSE client added")
		case s := <-b.defunctClients:
			delete(b.clients, s)
			close(s)
			logrus.Info("SSE client removed")
		case msg := <-b.messages:
			logrus.Infof("Message to be broadcasted: %s", msg)
			for s := range b.clients {
				s <- msg
			}
			logrus.Infof("Broadcasted message to %d SSE clients", len(b.clients))
		}
	}
}

// BroadcastHosts sends host data to all connected clients.
func (b *SSEBroker) BroadcastHosts(hosts interface{}) {
	logrus.Infof("BroadcastHosts: %s", hosts)
	data, err := json.Marshal(hosts)
	if err != nil {
		logrus.Errorf("Error marshalling host data for SSE broadcast: %v", err)
		return
	}
	b.messages <- data
}

// HTTPHandler handles the HTTP request for the SSE stream.
func (b *SSEBroker) HTTPHandler(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported!", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*") // For development

	messageChan := make(chan []byte)
	b.newClients <- messageChan

	defer func() {
		b.defunctClients <- messageChan
	}()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-messageChan:
			fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()
		}
	}
}
