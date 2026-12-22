package notify

import (
	"net/http"
	"testing"
	"time"
)

func TestTheNotifierHasItsOwnConnections(t *testing.T) {
	t.Parallel()
	n, err := New(t.Context(), nil, Options{Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Close)
	if own := n.opt.Client.Transport; own == nil || own == http.DefaultTransport {
		t.Fatal("whoever closes the idle connections of the process breaks a delivery that was received, and it is sent again")
	}
}
