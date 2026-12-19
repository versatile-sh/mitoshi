package fleet

import "testing"

func TestFleetRemoveFreesSlot(t *testing.T) {
	t.Parallel()
	f := New(newFakeHub(), nil, func(repo string) PollerHub {
		return &fakePoller{fakeHub: newFakeHub(), repo: repo, ran: make(chan struct{})}
	})
	if !f.Add("local/a") || f.Add("local/a") {
		t.Fatal("add semantics changed")
	}
	if !f.Remove("local/a") || f.Remove("local/a") {
		t.Fatal("remove should succeed once")
	}
	if !f.Add("local/a") {
		t.Fatal("slot not freed")
	}
}
