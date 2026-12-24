// Package notify shows notifications of the desktop.
package notify

// Note is one notification. A new one replaces an older one with the same key.
type Note struct {
	Key, Title, Body string
	// Open runs when the user clicks the notification, where the desktop supports that.
	Open func()
}
