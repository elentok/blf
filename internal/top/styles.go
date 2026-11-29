package top

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// Catppuccin Mocha, with the same values as internal/launcher/styles.go. Dark
// terminals only.
const (
	colorBase     = "#1e1e2e"
	colorSurface0 = "#313244"
	colorSurface1 = "#45475a"
	colorSurface2 = "#585b70"
	colorText     = "#cdd6f4"
	colorSubtext  = "#a6adc8"
	colorOverlay0 = "#6c7086"
	colorLavender = "#b4befe"
	colorBlue     = "#89b4fa"
	colorGreen    = "#a6e3a1"
	colorYellow   = "#f9e2af"
	colorRed      = "#f38ba8"
	colorPeach    = "#fab387"
)

func fg(color string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(color))
}

var (
	boldStyle     = fg(colorText).Bold(true)
	subStyle      = fg(colorSubtext)
	dimStyle      = fg(colorOverlay0)
	trackStyle    = fg(colorSurface0)
	lavenderStyle = fg(colorLavender)
	blueStyle     = fg(colorBlue)
	greenStyle    = fg(colorGreen)
	yellowStyle   = fg(colorYellow)
	redStyle      = fg(colorRed)
	textStyle     = fg(colorText)
	peachStyle    = fg(colorPeach)
	plainStyle    = lipgloss.NewStyle()
	buttonStyle   = fg(colorBase).Background(lipgloss.Color(colorRed)).Bold(true)

	activeViewStyle = lavenderStyle.Bold(true).Underline(true)
	sortedStyle     = lavenderStyle.Bold(true) // the heading of the sorted column
	processBarStyle = fg(colorSurface2)
	guideStyle      = fg(colorSurface1)
	noteStyle       = textStyle.Background(lipgloss.Color(colorBase))
	// The selected line has the track color as its background.
	selectedTrackStyle = fg(colorSurface1)
)

// bar draws a fraction as width cells. A fraction above 0 that rounds to no
// cells still shows a half cell, so it does not read as zero.
func bar(fraction float64, width int, style lipgloss.Style) string {
	return drawBar(fraction, width, style, trackStyle)
}

// drawBar is bar with the color of the empty part given.
func drawBar(fraction float64, width int, style, track lipgloss.Style) string {
	filled := max(0, min(width, int(math.Round(fraction*float64(width)))))
	head := strings.Repeat("━", filled)
	if fraction > 0 && filled == 0 {
		head, filled = "╸", 1
	}
	var out string
	if filled > 0 {
		out = style.Render(head)
	}
	if filled < width {
		out += track.Render(strings.Repeat("━", width-filled))
	}
	return out
}
