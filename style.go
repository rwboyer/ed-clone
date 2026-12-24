package main

import "github.com/charmbracelet/lipgloss"

// Muted phosphor palette modeled on the IBM 3279 extended-color terminal
// (wx3270 / suite3270 values): turquoise, pink, red, green, dim blue,
// neutral white, and yellow.
var (
	styleCmdPrompt   = lipgloss.NewStyle().Foreground(lipgloss.Color("#40E0D0")).Bold(true)                 // 3279 Turquoise
	styleInputPrompt = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF69B4")).Bold(true)                 // 3279 Pink
	styleErr         = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF0000")).Bold(true)                 // 3279 Red
	styleHint        = lipgloss.NewStyle().Foreground(lipgloss.Color("#5F87AF"))                            // 3279 dim Blue
	styleInfo        = lipgloss.NewStyle().Foreground(lipgloss.Color("#32CD32"))                            // 3279 Green
	styleLineNum     = lipgloss.NewStyle().Foreground(lipgloss.Color("#5F87AF"))                            // 3279 dim Blue gutter
	styleHelpTitle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#F5F5F5")).Bold(true).Underline(true) // 3279 Neutral White
	styleHelpCmd     = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD700")).Bold(true)                 // 3279 Yellow
)
