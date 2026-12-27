package ui

import (
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

type Config struct {
	Color  ColorMode
	Motion bool
}

func Run(config Config) error {
	model := newModel(newRenderer(os.Stdout, config.Color, noColorRequested()))
	model.motion.enabled = config.Motion
	_, err := tea.NewProgram(model, tea.WithAltScreen()).Run()
	return err
}
