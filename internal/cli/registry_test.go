package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegistryConfigLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registries.json")

	entry, err := UpsertRegistry(path, "prod", "http://127.0.0.1:8080", true)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Name != "prod" {
		t.Fatalf("unexpected registry: %+v", entry)
	}

	if err := SaveRegistryToken(path, "prod", "token-1"); err != nil {
		t.Fatal(err)
	}

	items, current, err := ListRegistries(path)
	if err != nil {
		t.Fatal(err)
	}
	if current != "prod" || len(items) != 1 || items[0].Token != "token-1" {
		t.Fatalf("unexpected registries: current=%s items=%+v", current, items)
	}

	resolved, err := (RegistryResolver{RegistryName: "prod", ConfigPath: path}).Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if resolved.APIBaseURL != "http://127.0.0.1:8080" || resolved.Token != "token-1" {
		t.Fatalf("unexpected resolved registry: %+v", resolved)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("unexpected registry config mode: %o", info.Mode().Perm())
	}

	if err := ClearRegistryToken(path, "prod"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveRegistry(path, "prod"); err != nil {
		t.Fatal(err)
	}

	items, current, err = ListRegistries(path)
	if err != nil {
		t.Fatal(err)
	}
	if current != "" || len(items) != 0 {
		t.Fatalf("expected empty config, current=%s items=%+v", current, items)
	}
}
