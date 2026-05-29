package dedup

import (
	"testing"
	"time"
)

func TestDedup_Basic(t *testing.T) {
	d := New(100 * time.Millisecond)
	defer d.Stop()

	if d.IsDuplicate("msg-1") {
		t.Fatal("first occurrence should not be duplicate")
	}
	if !d.IsDuplicate("msg-1") {
		t.Fatal("second occurrence should be duplicate")
	}
	if d.IsDuplicate("msg-2") {
		t.Fatal("different key should not be duplicate")
	}
}

func TestDedup_TTLExpiration(t *testing.T) {
	d := New(50 * time.Millisecond)
	defer d.Stop()

	if d.IsDuplicate("expire-test") {
		t.Fatal("should not be duplicate")
	}
	if !d.IsDuplicate("expire-test") {
		t.Fatal("should be duplicate before expiration")
	}

	time.Sleep(150 * time.Millisecond)

	if d.IsDuplicate("expire-test") {
		t.Fatal("should not be duplicate after TTL expiration")
	}
}
