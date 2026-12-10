package ui

import (
	"bytes"
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Masterminds/semver/v3"

	"github.com/devsolux/go-upgrade/v2/internal/module"
)

func TestSelectorModelToggleAndConfirm(t *testing.T) {
	model := NewSelectorModel(testModules(t, 2), 10)

	updated, _ := model.Update(key(tea.KeySpace, ""))
	model = updated.(SelectorModel)
	if got := len(model.SelectedModules()); got != 1 {
		t.Fatalf("selected modules = %d, want 1", got)
	}

	updated, cmd := model.Update(key(tea.KeyEnter, ""))
	model = updated.(SelectorModel)
	if !model.Confirmed() {
		t.Fatal("Confirmed() = false, want true")
	}
	if cmd == nil {
		t.Fatal("confirm command = nil, want tea.Quit command")
	}
}

func TestSelectorModelCancel(t *testing.T) {
	model := NewSelectorModel(testModules(t, 1), 10)

	updated, cmd := model.Update(key(tea.KeyEsc, ""))
	model = updated.(SelectorModel)
	if !model.Canceled() {
		t.Fatal("Canceled() = false, want true")
	}
	if cmd == nil {
		t.Fatal("cancel command = nil, want tea.Quit command")
	}
}

func TestSelectorModelMovementAndPageSize(t *testing.T) {
	model := NewSelectorModel(testModules(t, 5), 2)

	updated, _ := model.Update(key(tea.KeyDown, ""))
	model = updated.(SelectorModel)
	updated, _ = model.Update(key(tea.KeyDown, ""))
	model = updated.(SelectorModel)

	if model.Cursor() != 2 {
		t.Fatalf("Cursor() = %d, want 2", model.Cursor())
	}
	if model.Offset() != 1 {
		t.Fatalf("Offset() = %d, want 1", model.Offset())
	}

	updated, _ = model.Update(key(tea.KeyPgDown, ""))
	model = updated.(SelectorModel)
	if model.Cursor() != 4 {
		t.Fatalf("Cursor() after page down = %d, want 4", model.Cursor())
	}

	updated, _ = model.Update(key(tea.KeyPgUp, ""))
	model = updated.(SelectorModel)
	if model.Cursor() != 2 {
		t.Fatalf("Cursor() after page up = %d, want 2", model.Cursor())
	}
}

func TestSelectorModelToggleAll(t *testing.T) {
	model := NewSelectorModel(testModules(t, 3), 10)

	updated, _ := model.Update(key('a', "a"))
	model = updated.(SelectorModel)
	if got := len(model.SelectedModules()); got != 3 {
		t.Fatalf("selected modules = %d, want 3", got)
	}

	updated, _ = model.Update(key('a', "a"))
	model = updated.(SelectorModel)
	if got := len(model.SelectedModules()); got != 0 {
		t.Fatalf("selected modules after second toggle-all = %d, want 0", got)
	}
}

func TestSelectUpdatesEmptyList(t *testing.T) {
	selected, err := SelectUpdates(context.Background(), nil, 10, bytes.NewReader(nil), &bytes.Buffer{})
	if err != nil {
		t.Fatalf("SelectUpdates() error = %v", err)
	}
	if len(selected) != 0 {
		t.Fatalf("SelectUpdates() selected %d modules, want 0", len(selected))
	}
}

func key(code rune, text string) tea.KeyPressMsg {
	return tea.KeyPressMsg(tea.Key{Code: code, Text: text})
}

func testModules(t *testing.T, count int) []module.Module {
	t.Helper()

	modules := make([]module.Module, 0, count)
	for i := range count {
		from, err := semver.NewVersion("v1.0.0")
		if err != nil {
			t.Fatalf("semver.NewVersion(from) error = %v", err)
		}
		to, err := semver.NewVersion("v1.1.0")
		if err != nil {
			t.Fatalf("semver.NewVersion(to) error = %v", err)
		}
		modules = append(modules, module.Module{
			Name: "github.com/acme/lib" + string(rune('a'+i)),
			From: from,
			To:   to,
		})
	}
	return modules
}
