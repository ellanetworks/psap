package texts

import "testing"

func TestNotifierVersion(t *testing.T) {
	n := NewNotifier()

	v, ch := n.Version()
	if v != 0 {
		t.Fatalf("version = %d, want 0", v)
	}

	n.Notify()

	select {
	case <-ch:
	default:
		t.Fatal("the channel of version 0 is still open")
	}

	if v, _ := n.Version(); v != 1 {
		t.Fatalf("version = %d, want 1", v)
	}
}
