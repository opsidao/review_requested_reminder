package notify

import (
	"fmt"
	"log"
	"os/exec"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"

	"github.com/opsidao/review_requested_reminder/internal/platform"
)

const (
	dbusDest  = "org.freedesktop.Notifications"
	dbusPath  = "/org/freedesktop/Notifications"
	dbusIface = "org.freedesktop.Notifications"
)

// linuxNotifier talks to the freedesktop notification service over D-Bus and
// listens for ActionInvoked so clicking a notification opens its URL.
type linuxNotifier struct {
	appName string
	conn    *dbus.Conn

	mu   sync.Mutex
	urls map[uint32]string
}

func newPlatform(appName string) Notifier {
	n := &linuxNotifier{appName: appName, urls: map[uint32]string{}}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		log.Printf("D-Bus unavailable (%v); falling back to notify-send", err)
		return n
	}
	n.conn = conn
	for _, member := range []string{"ActionInvoked", "NotificationClosed"} {
		if err := conn.AddMatchSignal(dbus.WithMatchInterface(dbusIface), dbus.WithMatchMember(member)); err != nil {
			log.Printf("subscribing to %s: %v", member, err)
		}
	}
	signals := make(chan *dbus.Signal, 16)
	conn.Signal(signals)
	go n.listen(signals)
	return n
}

func (n *linuxNotifier) listen(signals <-chan *dbus.Signal) {
	for sig := range signals {
		if len(sig.Body) == 0 {
			continue
		}
		id, ok := sig.Body[0].(uint32)
		if !ok {
			continue
		}
		n.mu.Lock()
		url := n.urls[id]
		delete(n.urls, id)
		n.mu.Unlock()
		if sig.Name == dbusIface+".ActionInvoked" && url != "" {
			if err := platform.Open(url); err != nil {
				log.Printf("opening %s: %v", url, err)
			}
		}
	}
}

func (n *linuxNotifier) Notify(notif Notification) error {
	if n.conn == nil {
		return exec.Command("notify-send", "-a", n.appName, notif.Title, notif.Body).Run()
	}
	var actions []string
	if notif.URL != "" {
		// "default" is triggered by clicking the notification body.
		actions = []string{"default", "Open", "open", "Open PR"}
	}
	hints := map[string]dbus.Variant{}
	var id uint32
	err := n.conn.Object(dbusDest, dbusPath).Call(dbusIface+".Notify", 0,
		n.appName, uint32(0), "", notif.Title, escapeMarkup(notif.Body), actions, hints, int32(-1),
	).Store(&id)
	if err != nil {
		return fmt.Errorf("D-Bus Notify: %w", err)
	}
	if notif.URL != "" {
		n.mu.Lock()
		n.urls[id] = notif.URL
		n.mu.Unlock()
	}
	return nil
}

func (n *linuxNotifier) Close() {
	if n.conn != nil {
		n.conn.Close()
	}
}

// Notification servers may interpret the body as a markup subset.
var markupEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func escapeMarkup(s string) string { return markupEscaper.Replace(s) }
