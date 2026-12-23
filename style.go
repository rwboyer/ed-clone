package main

import "github.com/charmbracelet/lipgloss"

var (
	styleCmdPrompt   = lipgloss.NewStyle().Foreground(lipgloss.Color("14")).Bold(true) // cyan
	styleInputPrompt = lipgloss.NewStyle().Foreground(lipgloss.Color("13")).Bold(true) // magenta
	styleErr         = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true)  // red
	styleHint        = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))             // dim
	styleInfo        = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))            // green
	styleLineNum     = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))             // dim gutter
	styleHelpTitle   = lipgloss.NewStyle().Foreground(lipgloss.Color("14")).Bold(true).Underline(true)
	styleHelpCmd     = lipgloss.NewStyle().Foreground(lipgloss.Color("11")).Bold(true) // yellow
)
