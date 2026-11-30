package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBuildSessionEntriesUnifiedAutoAndCustomGroups(t *testing.T) {
	items := []SessionItem{
		{ID: 1, Title: "1. bash", WorkingDir: "/tmp/proj-a"},
		{ID: 2, Title: "2. bash", WorkingDir: "/tmp/proj-b"},
		{ID: 3, Title: "3. bash", WorkingDir: "/tmp/proj-a/"},
		{ID: 4, Title: "4. bash", WorkingDir: "/tmp/other", CustomGroupID: "custom:1", CustomGroupName: "Backend"},
		{ID: 5, Title: "5. bash", WorkingDir: "/tmp/proj-a", CustomGroupID: "custom:1", CustomGroupName: "Backend"},
	}

	tiledGroups := map[string]bool{
		"dir:/tmp/proj-a": true,
	}

	entries := buildSessionEntries(items, 3, tiledGroups)
	if len(entries) != 3 {
		t.Fatalf("esperado 3 entradas (grupo pasta, solto, grupo custom), obtido %d: %#v", len(entries), entries)
	}

	// Grupo automático por pasta (/tmp/proj-a -> itens 0 e 2; item 4 pertence ao grupo custom:1)
	if !entries[0].IsGroup || entries[0].Group.IsCustom || !entries[0].Group.IsTiled {
		t.Fatalf("entrada 0 deveria ser grupo de pasta com IsTiled=true, obtido %#v", entries[0])
	}
	if !reflect.DeepEqual(entries[0].Group.MemberPos, []int{0, 2}) {
		t.Fatalf("MemberPos grupo pasta = %v, esperado [0 2]", entries[0].Group.MemberPos)
	}
	if !entries[0].Group.HasActive {
		t.Fatalf("grupo pasta deveria estar ativo para pane ID 3")
	}

	// Item solto (/tmp/proj-b)
	if entries[1].IsGroup || entries[1].Item.ID != 2 {
		t.Fatalf("entrada 1 deveria ser item solto ID 2, obtido %#v", entries[1])
	}

	// Grupo customizado (custom:1 -> Backend) mesmo com pastas diferentes
	if !entries[2].IsGroup || !entries[2].Group.IsCustom || entries[2].Group.Label != "Backend" {
		t.Fatalf("entrada 2 deveria ser grupo customizado Backend, obtido %#v", entries[2])
	}
	if !reflect.DeepEqual(entries[2].Group.MemberPos, []int{3, 4}) {
		t.Fatalf("MemberPos grupo custom = %v, esperado [3 4]", entries[2].Group.MemberPos)
	}
}

func TestBuildSessionEntriesDynamicUngroupAndPruneCollapsed(t *testing.T) {
	initial := []SessionItem{
		{ID: 1, Title: "1", WorkingDir: "/tmp/workspace"},
		{ID: 2, Title: "2", WorkingDir: "/tmp/workspace"},
	}
	entries := buildSessionEntries(initial, 1, nil)
	if len(entries) != 1 || !entries[0].IsGroup {
		t.Fatalf("esperado 1 grupo inicialmente, obtido %#v", entries)
	}

	collapsed := map[string]bool{
		"dir:/tmp/workspace": true,
		"dir:/tmp/antigo":    true,
	}
	pruneCollapsedGroups(collapsed, entries)
	if !collapsed["dir:/tmp/workspace"] || collapsed["dir:/tmp/antigo"] {
		t.Fatalf("estado de collapsed após prune inesperado: %#v", collapsed)
	}

	// Simula um terminal dando cd para outra pasta
	afterCD := []SessionItem{
		{ID: 1, Title: "1", WorkingDir: "/tmp/workspace"},
		{ID: 2, Title: "2", WorkingDir: "/tmp/outra-pasta"},
	}
	entriesAfterCD := buildSessionEntries(afterCD, 2, nil)
	if len(entriesAfterCD) != 2 || entriesAfterCD[0].IsGroup || entriesAfterCD[1].IsGroup {
		t.Fatalf("após cd deveriam ser 2 itens soltos, obtido %#v", entriesAfterCD)
	}
	pruneCollapsedGroups(collapsed, entriesAfterCD)
	if len(collapsed) != 0 {
		t.Fatalf("esperado mapa collapsed vazio quando não há mais grupos, obtido %#v", collapsed)
	}
}

func TestFormatFolderLabelAndColorDeterminism(t *testing.T) {
	homeDir, err := os.UserHomeDir()
	if err == nil && homeDir != "" {
		if got := formatFolderLabel(filepath.Clean(homeDir)); got != "~" {
			t.Errorf("formatFolderLabel(HOME) = %q, esperado ~", got)
		}
	}
	if got := formatFolderLabel("/"); got != "/" {
		t.Errorf("formatFolderLabel(/) = %q, esperado /", got)
	}
	if got := formatFolderLabel("/var/log/nginx"); got != "nginx" {
		t.Errorf("formatFolderLabel(/var/log/nginx) = %q, esperado nginx", got)
	}

	colorA := groupAccentColor("custom:1")
	colorB := groupAccentColor("custom:1")
	if colorA != colorB {
		t.Errorf("groupAccentColor deveria ser determinístico: %v != %v", colorA, colorB)
	}
}
