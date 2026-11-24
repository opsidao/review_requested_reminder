// Package notify shows desktop notifications that open a URL when clicked.
package notify

type Notification struct {
	Title string
	Body  string
	// URL opened when the notification is clicked. Optional.
	URL string
}

type Notifier interface {
	Notify(n Notification) error
	Close()
}

// New returns the best notifier available on this platform.
func New(appName string) Notifier { return newPlatform(appName) }
