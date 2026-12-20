package config

import "testing"

func TestPollingSyncDefaultsToOnDemandAndAcceptsOnlyTheTwoModes(t *testing.T) {
	t.Parallel()
	c, err := Parse("x.yaml", []byte("repos: [o/r]\n"), nil)
	if err != nil || c.Polling.SyncMode() != SyncOnDemand {
		t.Fatalf("default = %q, %v", c.Polling.SyncMode(), err)
	}
	c, err = Parse("x.yaml", []byte("polling:\n  sync: background\n"), nil)
	if err != nil || c.Polling.SyncMode() != SyncBackground {
		t.Fatalf("background = %q, %v", c.Polling.SyncMode(), err)
	}
	if _, err = Parse("x.yaml", []byte("polling:\n  sync: sometimes\n"), nil); err == nil {
		t.Fatal("an unknown sync mode was accepted")
	}
}
