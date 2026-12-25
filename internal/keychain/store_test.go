package keychain

import "testing"

func TestServiceSeparatesAccountAndEndpoint(t *testing.T) {
	base := Item{Host: "127.0.0.1", Username: "work@example.invalid", IMAP: 1143, SMTP: 1025}
	for _, change := range []func(*Item){
		func(i *Item) { i.Username = "Work@example.invalid" },
		func(i *Item) { i.Host = "localhost" },
		func(i *Item) { i.IMAP++ },
		func(i *Item) { i.SMTP++ },
	} {
		next := base
		change(&next)
		if base.service() == next.service() {
			t.Errorf("colliding scopes for %+v and %+v", base, next)
		}
	}
}

func TestUnsupportedNeverFallsBack(t *testing.T) {
	if Supported {
		t.Skip("requires a build without native Keychain")
	}
	native := Native{}
	if s, err := native.Read(Item{}, false); err != ErrUnavailable || s != "" {
		t.Fatal("unexpected credential")
	}
	if native.Add(Item{}, "fixture", false) != ErrUnavailable || native.Save(Item{}, "fixture", false) != ErrUnavailable || native.Delete(Item{}, false) != ErrUnavailable {
		t.Fatal("unsupported write succeeded")
	}
}
