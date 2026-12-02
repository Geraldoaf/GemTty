package vault

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestVaultLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.enc")
	v := New(path)

	if v.Exists() {
		t.Fatalf("expected vault not to exist initially")
	}

	if err := v.Unlock("mestra123"); err != nil {
		t.Fatalf("Unlock(create) failed: %v", err)
	}
	if !v.Exists() || !v.IsUnlocked() {
		t.Fatalf("expected vault to exist and be unlocked")
	}

	if err := v.Upsert(Entry{Name: "sudo local", Secret: "rootpass", SendEnter: true}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	if err := v.Upsert(Entry{Name: "prod", Secret: "prodpass", SendEnter: false}); err != nil {
		t.Fatalf("Upsert 2 failed: %v", err)
	}

	v.Lock()
	if v.IsUnlocked() {
		t.Fatalf("expected vault to be locked")
	}

	v2 := New(path)
	if err := v2.Unlock("errada"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword, got %v", err)
	}
	if err := v2.Unlock("mestra123"); err != nil {
		t.Fatalf("Unlock(reopen) failed: %v", err)
	}

	entries := v2.Entries()
	if len(entries) != 2 || entries[0].Name != "sudo local" || entries[0].Secret != "rootpass" {
		t.Fatalf("unexpected entries: %+v", entries)
	}

	if err := v2.Delete("prod"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if len(v2.Entries()) != 1 {
		t.Fatalf("expected 1 entry after Delete, got %d", len(v2.Entries()))
	}
}
