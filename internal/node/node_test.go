package node

import (
	"encoding/json"
	"fieldnode/internal/sim"
	mqtt "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"
	"net"
	"net/http/httptest"
	"testing"
	"time"
)

func broker(t *testing.T, addr string, messages chan []byte) (*mqtt.Server, string) {
	t.Helper()
	s := mqtt.New(&mqtt.Options{InlineClient: true})
	if err := s.AddHook(new(auth.AllowHook), nil); err != nil {
		t.Fatal(err)
	}
	l := listeners.NewTCP(listeners.Config{ID: "test", Address: addr})
	if err := s.AddListener(l); err != nil {
		t.Fatal(err)
	}
	if err := s.Serve(); err != nil {
		t.Fatal(err)
	}
	if err := s.Subscribe(Topic, 1, func(_ *mqtt.Client, _ packets.Subscription, p packets.Packet) {
		messages <- append([]byte(nil), p.Payload...)
	}); err != nil {
		t.Fatal(err)
	}
	return s, l.Address()
}

func listen(t *testing.T, addr string) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	go sim.Serve(l)
	return l
}

func check(t *testing.T, n *Node, code int, state string, published, failed int) Status {
	t.Helper()
	w := httptest.NewRecorder()
	n.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/health", nil))
	var s Status
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if w.Code != code || s.State != state || s.Published != published || s.Failures != failed {
		t.Fatalf("expected %d %s, got %d %s", code, state, w.Code, w.Body.String())
	}
	return s
}

func receive(t *testing.T, messages chan []byte, s Status) {
	t.Helper()
	select {
	case data := <-messages:
		var r Reading
		if err := json.Unmarshal(data, &r); err != nil {
			t.Fatal(err)
		}
		if s.Last == nil || s.LastAck == nil || r != *s.Last || r.BatteryMV < 12000 || r.BatteryMV > 12800 || r.TemperatureC < 22 || r.TemperatureC >= 26 {
			t.Fatalf("unexpected payload %s", data)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no telemetry received")
	}
}

func TestOutagesAndRecovery(t *testing.T) {
	messages := make(chan []byte, 10)
	b, addr := broker(t, "127.0.0.1:0", messages)
	l := listen(t, "127.0.0.1:0")
	sensor := l.Addr().String()
	n := New(sensor, "tcp://"+addr)
	defer n.client.Disconnect(100)
	check(t, n, 503, "starting", 0, 0)
	n.Poll()
	first := check(t, n, 200, "ok", 1, 0)
	receive(t, messages, first)

	l.Close()
	n.Poll()
	missing := check(t, n, 503, "sensor_unavailable", 1, 1)
	if *missing.Last != *first.Last || len(messages) > 0 {
		t.Fatal("unexpected reading during sensor outage")
	}
	l = listen(t, sensor)
	defer l.Close()
	n.Poll()
	receive(t, messages, check(t, n, 200, "ok", 2, 1))

	b.Close()
	n.Poll()
	offline := check(t, n, 503, "broker_unavailable", 2, 2)
	if !offline.Last.Time.After(*offline.LastAck) {
		t.Fatal("expected a fresh reading without a new ack")
	}
	b, _ = broker(t, addr, messages)
	defer b.Close()
	n.Poll()
	recovered := check(t, n, 200, "ok", 3, 2)
	receive(t, messages, recovered)
	if !recovered.Last.Time.After(offline.Last.Time) {
		t.Fatal("replayed stale reading")
	}
}
