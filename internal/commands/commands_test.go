package commands

import "testing"

func TestAllContainsOnlyPing(t *testing.T) {
	all := All()
	if len(all) != 1 {
		t.Fatalf("got %d commands, want 1", len(all))
	}
	if all[0].Spec == nil || all[0].Spec.Name != "ping" {
		t.Fatalf("expected /ping, got %#v", all[0].Spec)
	}
	if all[0].Handle == nil {
		t.Fatal("ping handler is nil")
	}
}

func TestByNameFindsPing(t *testing.T) {
	cmd, ok := ByName("ping")
	if !ok {
		t.Fatal("ping command not found")
	}
	if cmd.Spec.Description == "" {
		t.Fatal("ping description is empty")
	}
	if _, ok := ByName("help"); ok {
		t.Fatal("unexpected command registered")
	}
}
