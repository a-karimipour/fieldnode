// Package node samples a Modbus device and reports broker-acknowledged telemetry.
package node

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/goburrow/modbus"
	"log"
	"net/http"
	"sync"
	"time"
)

const Topic = "fieldnode/demo/telemetry"

type Reading struct {
	Time         time.Time `json:"sampled_at"`
	BatteryMV    uint16    `json:"battery_mv"`
	TemperatureC float64   `json:"temperature_c"`
}

type Status struct {
	State     string     `json:"state"`
	Last      *Reading   `json:"last_reading,omitempty"`
	LastAck   *time.Time `json:"last_ack,omitempty"`
	Published int        `json:"published"`
	Failures  int        `json:"failed_cycles"`
}

type Node struct {
	sensor string
	client mqtt.Client
	mu     sync.RWMutex
	status Status
}

func New(sensor, broker string) *Node {
	opts := mqtt.NewClientOptions().AddBroker(broker).SetClientID("fieldnode-demo").
		SetAutoReconnect(false).SetConnectTimeout(2 * time.Second).SetWriteTimeout(2 * time.Second)
	return &Node{sensor: sensor, client: mqtt.NewClient(opts), status: Status{State: "starting"}}
}

func read(addr string) (*Reading, error) {
	h := modbus.NewTCPClientHandler(addr)
	h.Timeout = 2 * time.Second
	h.SlaveId = 1
	defer h.Close()
	data, err := modbus.NewClient(h).ReadHoldingRegisters(0, 2)
	if err != nil {
		return nil, err
	}
	if len(data) != 4 {
		return nil, fmt.Errorf("expected 4 bytes, got %d", len(data))
	}
	return &Reading{time.Now().UTC(), binary.BigEndian.Uint16(data), float64(int16(binary.BigEndian.Uint16(data[2:]))) / 10}, nil
}

func wait(t mqtt.Token) error {
	if !t.WaitTimeout(3 * time.Second) {
		return fmt.Errorf("MQTT timeout")
	}
	return t.Error()
}

func (n *Node) publish(r *Reading) error {
	if !n.client.IsConnected() {
		if err := wait(n.client.Connect()); err != nil {
			return err
		}
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err = wait(n.client.Publish(Topic, 1, false, data)); err != nil {
		n.client.Disconnect(0)
	}
	return err
}

// Poll serializes work in one loop. Never replay a stale sample as current.
func (n *Node) Poll() {
	r, err := read(n.sensor)
	state := "sensor_unavailable"
	if err == nil {
		err = n.publish(r)
		state = "broker_unavailable"
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if r != nil {
		n.status.Last = r
	}
	if err == nil {
		state = "ok"
		now := time.Now().UTC()
		n.status.LastAck = &now
		n.status.Published++
	} else {
		n.status.Failures++
	}
	if state != n.status.State {
		log.Printf("state=%s error=%v", state, err)
	}
	n.status.State = state
}

func (n *Node) Run(ctx context.Context, interval time.Duration) {
	defer n.client.Disconnect(250)
	for {
		n.Poll()
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (n *Node) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		n.mu.RLock()
		s := n.status
		n.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if s.State != "ok" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		json.NewEncoder(w).Encode(s)
	})
	return mux
}
