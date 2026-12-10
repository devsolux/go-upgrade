package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/devsolux/go-upgrade/v2/internal/module"
)

var ErrCanceled = errors.New("selection canceled")

type SelectorModel struct {
	modules   []module.Module
	pageSize  int
	cursor    int
	offset    int
	selected  map[int]bool
	confirmed bool
	canceled  bool
}

func NewSelectorModel(modules []module.Module, pageSize int) SelectorModel {
	return SelectorModel{
		modules:  modules,
		pageSize: min(max(1, pageSize), max(1, len(modules))),
		selected: make(map[int]bool),
	}
}

func SelectUpdates(ctx context.Context, modules []module.Module, pageSize int, in io.Reader, out io.Writer) ([]module.Module, error) {
	if len(modules) == 0 {
		return nil, nil
	}

	model := NewSelectorModel(modules, pageSize)
	program := tea.NewProgram(
		model,
		tea.WithContext(ctx),
		tea.WithInput(in),
		tea.WithOutput(out),
	)
	finalModel, err := program.Run()
	if err != nil {
		return nil, err
	}

	selectedModel, ok := finalModel.(SelectorModel)
	if !ok {
		return nil, fmt.Errorf("unexpected selector model type %T", finalModel)
	}
	if !selectedModel.Confirmed() {
		return nil, ErrCanceled
	}
	return selectedModel.SelectedModules(), nil
}

func (m SelectorModel) Init() tea.Cmd {
	return nil
}

func (m SelectorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}

	switch key.String() {
	case "ctrl+c", "q", "esc":
		m.canceled = true
		return m, tea.Quit
	case "enter":
		m.confirmed = true
		return m, tea.Quit
	case "up", "k":
		m.moveUp()
	case "down", "j":
		m.moveDown()
	case "pgup":
		m.pageUp()
	case "pgdown":
		m.pageDown()
	case " ", "space":
		m.toggleCurrent()
	case "a":
		m.toggleAll()
	}

	return m, nil
}

func (m SelectorModel) View() tea.View {
	if len(m.modules) == 0 {
		return tea.NewView("No updates available.\n")
	}

	var b strings.Builder
	fmt.Fprintln(&b, "Choose which modules to update")
	fmt.Fprintln(&b)

	end := min(len(m.modules), m.offset+m.pageSize)
	nameWidth := maxNameLen(m.modules)
	versionWidth := maxFromLen(m.modules)
	for i := m.offset; i < end; i++ {
		cursor := " "
		if i == m.cursor {
			cursor = ">"
		}

		checked := " "
		if m.selected[i] {
			checked = "x"
		}

		mod := m.modules[i]
		fmt.Fprintf(&b, "%s [%s] %s %s -> %s\n", cursor, checked, mod.FormatName(nameWidth), mod.FormatFrom(versionWidth), mod.FormatTo())
	}

	if len(m.modules) > m.pageSize {
		fmt.Fprintf(&b, "\n%d-%d of %d\n", m.offset+1, end, len(m.modules))
	}
	fmt.Fprintln(&b, "\nup/down/k/j move  space toggle  a toggle all  enter confirm  q/esc cancel")

	return tea.NewView(b.String())
}

func (m SelectorModel) SelectedModules() []module.Module {
	selected := make([]module.Module, 0, len(m.selected))
	for i, mod := range m.modules {
		if m.selected[i] {
			selected = append(selected, mod)
		}
	}
	return selected
}

func (m SelectorModel) Confirmed() bool {
	return m.confirmed
}

func (m SelectorModel) Canceled() bool {
	return m.canceled
}

func (m SelectorModel) Cursor() int {
	return m.cursor
}

func (m SelectorModel) Offset() int {
	return m.offset
}

func (m *SelectorModel) moveUp() {
	if len(m.modules) == 0 || m.cursor == 0 {
		return
	}
	m.cursor--
	m.ensureVisible()
}

func (m *SelectorModel) moveDown() {
	if len(m.modules) == 0 || m.cursor >= len(m.modules)-1 {
		return
	}
	m.cursor++
	m.ensureVisible()
}

func (m *SelectorModel) pageUp() {
	if len(m.modules) == 0 {
		return
	}
	m.cursor = max(0, m.cursor-m.pageSize)
	m.ensureVisible()
}

func (m *SelectorModel) pageDown() {
	if len(m.modules) == 0 {
		return
	}
	m.cursor = min(len(m.modules)-1, m.cursor+m.pageSize)
	m.ensureVisible()
}

func (m *SelectorModel) toggleCurrent() {
	if len(m.modules) == 0 {
		return
	}
	if m.selected[m.cursor] {
		delete(m.selected, m.cursor)
		return
	}
	m.selected[m.cursor] = true
}

func (m *SelectorModel) toggleAll() {
	if len(m.modules) == 0 {
		return
	}
	if len(m.selected) == len(m.modules) {
		clear(m.selected)
		return
	}
	for i := range m.modules {
		m.selected[i] = true
	}
}

func (m *SelectorModel) ensureVisible() {
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+m.pageSize {
		m.offset = m.cursor - m.pageSize + 1
	}
}

func maxNameLen(modules []module.Module) int {
	maxLen := 0
	for _, mod := range modules {
		maxLen = max(maxLen, len(mod.Name))
	}
	return maxLen
}

func maxFromLen(modules []module.Module) int {
	maxLen := 0
	for _, mod := range modules {
		maxLen = max(maxLen, len(mod.From.String()))
	}
	return maxLen
}
