package notify

import (
	"html"
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	service       = "org.freedesktop.Notifications"
	object        = "/org/freedesktop/Notifications"
	clicked       = "default"
	timeoutOfUser = int32(-1)
)

type Notifier struct {
	bus *dbus.Conn

	mu    sync.Mutex
	shown map[string]uint32
	open  map[uint32]func()
}

func New() (*Notifier, error) {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	if err := bus.AddMatchSignal(dbus.WithMatchInterface(service), dbus.WithMatchObjectPath(object)); err != nil {
		_ = bus.Close()
		return nil, err
	}
	n := &Notifier{bus: bus, shown: map[string]uint32{}, open: map[uint32]func(){}}
	signals := make(chan *dbus.Signal, 16)
	bus.Signal(signals)
	go func() {
		for s := range signals {
			n.handle(s)
		}
	}()
	return n, nil
}

func (n *Notifier) Show(note Note) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	hints := map[string]dbus.Variant{"desktop-entry": dbus.MakeVariant("signoff")}
	var id uint32
	err := n.bus.Object(service, object).Call(service+".Notify", 0, "Signoff", n.shown[note.Key], "signoff",
		note.Title, html.EscapeString(note.Body), []string{clicked, "Open"}, hints, timeoutOfUser).Store(&id)
	if err != nil {
		return err
	}
	n.shown[note.Key] = id
	n.open[id] = note.Open
	return nil
}

func (n *Notifier) handle(s *dbus.Signal) {
	if len(s.Body) < 2 {
		return
	}
	id, _ := s.Body[0].(uint32)
	n.mu.Lock()
	open := n.open[id]
	if s.Name == service+".NotificationClosed" {
		delete(n.open, id)
	}
	n.mu.Unlock()
	if action, _ := s.Body[1].(string); s.Name == service+".ActionInvoked" && action == clicked && open != nil {
		go open()
	}
}
