package texts

import "testing"

func TestNotifierVersion(t *testing.T) {
	n := NewNotifier()

	v, ch := n.Version()
	if v == 0 {
		t.Fatal("version starts at 0, so a client's version from before a restart can match it")
	}

	n.Notify()

	select {
	case <-ch:
	default:
		t.Fatal("the channel of the first version is still open")
	}

	if next, _ := n.Version(); next != v+1 {
		t.Fatalf("version = %d, want %d", next, v+1)
	}
}
