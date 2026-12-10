package ui

import "testing"

func TestSidebarCycleState(t *testing.T) {
	sidebar := NewSidebar()
	if sidebar.State != SidebarAutoHide {
		t.Fatalf("estado inicial = %v, esperado SidebarAutoHide", sidebar.State)
	}

	if got := sidebar.CycleState(); got != SidebarPinned {
		t.Fatalf("primeiro ciclo = %v, esperado SidebarPinned", got)
	}
	if !sidebar.IsPinned() || !sidebar.IsOpen || sidebar.TargetWidth != sidebarWidth {
		t.Fatalf("sidebar fixa deveria estar aberta: pinned=%v open=%v target=%v", sidebar.IsPinned(), sidebar.IsOpen, sidebar.TargetWidth)
	}

	if got := sidebar.CycleState(); got != SidebarClosed {
		t.Fatalf("segundo ciclo = %v, esperado SidebarClosed", got)
	}
	if sidebar.IsPinned() || !sidebar.IsClosedFixed() || sidebar.IsOpen || sidebar.TargetWidth != 0 {
		t.Fatalf("sidebar fechada deveria ignorar o mouse: pinned=%v closed=%v open=%v target=%v", sidebar.IsPinned(), sidebar.IsClosedFixed(), sidebar.IsOpen, sidebar.TargetWidth)
	}

	if got := sidebar.CycleState(); got != SidebarAutoHide {
		t.Fatalf("terceiro ciclo = %v, esperado SidebarAutoHide", got)
	}
	if sidebar.IsPinned() || sidebar.IsClosedFixed() {
		t.Fatalf("sidebar automática não deveria estar fixa nem fechada: %v", sidebar.State)
	}
}

func TestSidebarTogglePinKeepsButtonBehavior(t *testing.T) {
	sidebar := NewSidebar()

	sidebar.TogglePin()
	if !sidebar.IsPinned() || !sidebar.IsOpen || sidebar.TargetWidth != sidebarWidth {
		t.Fatal("fixar pelo botão deveria abrir a sidebar")
	}

	sidebar.TogglePin()
	if sidebar.IsPinned() || sidebar.State != SidebarAutoHide || !sidebar.IsOpen {
		t.Fatalf("desafixar deveria voltar ao modo automático mantendo a sidebar aberta: %v", sidebar.State)
	}

	sidebar.State = SidebarClosed
	sidebar.IsOpen = false
	sidebar.TargetWidth = 0
	sidebar.TogglePin()
	if !sidebar.IsPinned() || !sidebar.IsOpen || sidebar.TargetWidth != sidebarWidth {
		t.Fatal("fixar pelo botão deveria sair do modo fechado")
	}
}

func TestSidebarStateLabels(t *testing.T) {
	labels := map[SidebarState]string{
		SidebarAutoHide: "Sidebar automática (abre ao aproximar o mouse)",
		SidebarPinned:   "Sidebar fixa aberta",
		SidebarClosed:   "Sidebar fechada",
	}
	for state, want := range labels {
		if got := state.Label(); got != want {
			t.Errorf("Label(%v) = %q, esperado %q", state, got, want)
		}
	}
}

func TestSidebarBoundsRespectPinState(t *testing.T) {
	sidebar := NewSidebar()
	sidebar.CurrentWidth = 100
	sidebar.TargetWidth = 100

	auto := sidebar.TerminalBounds(800, 600)
	if auto.X != 100 || auto.Width != 700 {
		t.Fatalf("bounds automáticos inesperados: %+v", auto)
	}

	sidebar.State = SidebarPinned
	pinned := sidebar.TerminalBounds(800, 600)
	if pinned.X != 104 || pinned.Y != 8 || pinned.Width != 688 || pinned.Height != 584 {
		t.Fatalf("bounds fixos inesperados: %+v", pinned)
	}
}
