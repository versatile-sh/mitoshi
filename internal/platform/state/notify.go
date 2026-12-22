package state

import "sync"

const (
	// TopicSession carries the hashed id of a session that changed or ended; "*" means every session.
	TopicSession = "session"
	// TopicPermissions carries a login whose cached repository permissions must be dropped; "*" means every login.
	TopicPermissions = "permissions"
	// TopicSettings carries "scope/key" of a settings document that changed.
	TopicSettings = "settings"
	// TopicDirectory says that the provisioned people or groups changed; its id is always "*".
	TopicDirectory = "directory"
)

// AllIDs is the notification id that means "everything under this topic".
const AllIDs = "*"

// Notifier is a best-effort wake-up channel between replicas; a lost message is covered by short cache lifetimes and periodic checks.
type Notifier interface {
	Publish(topic, id string)
	Subscribe(topic string, fn func(id string)) (stop func())
}

type localNotifier struct {
	mu   sync.Mutex
	next int
	subs map[string]map[int]func(string)
}

// NewLocalNotifier returns an in-process Notifier.
func NewLocalNotifier() Notifier { return &localNotifier{subs: map[string]map[int]func(string){}} }

func (n *localNotifier) Publish(topic, id string) {
	n.mu.Lock()
	fns := make([]func(string), 0, len(n.subs[topic]))
	for _, fn := range n.subs[topic] {
		fns = append(fns, fn)
	}
	n.mu.Unlock()
	for _, fn := range fns {
		fn(id)
	}
}

func (n *localNotifier) Subscribe(topic string, fn func(string)) func() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.next++
	k := n.next
	if n.subs[topic] == nil {
		n.subs[topic] = map[int]func(string){}
	}
	n.subs[topic][k] = fn
	return func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		delete(n.subs[topic], k)
	}
}
