package top

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// Catppuccin Mocha, with the same values as internal/launcher/styles.go. Dark
// terminals only.
const (
	colorSurface0 = "#313244"
	colorText     = "#cdd6f4"
	colorSubtext  = "#a6adc8"
	colorOverlay0 = "#6c7086"
	colorLavender = "#b4befe"
	colorBlue     = "#89b4fa"
	colorGreen    = "#a6e3a1"
	colorYellow   = "#f9e2af"
	colorRed      = "#f38ba8"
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
)

// bar draws a fraction as width cells. A fraction above 0 that rounds to no
// cells still shows a half cell, so it does not read as zero.
func bar(fraction float64, width int, style lipgloss.Style) string {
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
		out += trackStyle.Render(strings.Repeat("━", width-filled))
	}
	return out
}
