package ui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
)

func RenderUI() {
	// Box style
	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#00FF87")).
		Width(30).
		Height(15).
		Padding(2).
		Align(lipgloss.Center, lipgloss.Center)

	fmt.Println(boxStyle.Render("Welcome to Multi-KXT!"))
}
