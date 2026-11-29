package top

import (
	"fmt"
	"math"

	"charm.land/lipgloss/v2"
)

const headerBarWidth = 18

const (
	bytesPerMB = 1 << 20
	bytesPerGB = 1 << 30
)

// header returns the bars line and the swap and pressure line. busy is the busy
// fraction of the whole Mac, nil if unknown. Only the wide layout exists, so the
// screen width is not used yet.
func header(t Totals, busy *float64, _ int) []string {
	cpuBar, cpuLabel := headerCPU(t, busy)
	memoryBar, used, total := headerMemory(t)
	bars := "  " + subStyle.Render("CPU ") + cpuBar + "  " + boldStyle.Render(cpuLabel) +
		"    " + subStyle.Render("Memory ") + memoryBar + "  " + boldStyle.Render(used) +
		subStyle.Render(" / "+total+" GB")

	swap := "?"
	if t.Swap != nil {
		swap = formatMemory(*t.Swap)
	}
	word, wordStyle := pressureWord(t.Pressure)
	status := "  " + dimStyle.Render("swap "+swap+" · pressure ") + wordStyle.Render(word)

	return []string{bars, status}
}

func headerCPU(t Totals, busy *float64) (barText, label string) {
	if busy == nil {
		label = "…" // there is no second sample yet
		if t.CPU == nil {
			label = "?"
		}
		return bar(0, headerBarWidth, blueStyle), label
	}
	percent := int(math.Round(*busy * 100))
	style := blueStyle
	switch {
	case percent >= 85:
		style = redStyle
	case percent >= 60:
		style = yellowStyle
	}
	label = fmt.Sprintf("%d%% · %.1f of %d cores", percent, *busy*float64(t.Cores), t.Cores)
	return bar(*busy, headerBarWidth, style), label
}

func headerMemory(t Totals) (barText, used, total string) {
	used, total = "?", "?"
	if t.MemoryUsed != nil {
		used = fmt.Sprintf("%.1f", float64(*t.MemoryUsed)/bytesPerGB)
	}
	if t.MemoryTotal != nil {
		total = fmt.Sprintf("%.0f", float64(*t.MemoryTotal)/bytesPerGB)
	}

	fraction := 0.0
	if t.MemoryUsed != nil && t.MemoryTotal != nil && *t.MemoryTotal > 0 {
		fraction = float64(*t.MemoryUsed) / float64(*t.MemoryTotal)
	}
	style := lavenderStyle
	if t.Pressure != nil {
		switch *t.Pressure {
		case pressureWarning:
			style = yellowStyle
		case pressureCritical:
			style = redStyle
		}
	}
	return bar(fraction, headerBarWidth, style), used, total
}

func pressureWord(p *Pressure) (string, lipgloss.Style) {
	if p != nil {
		switch *p {
		case pressureNormal:
			return "normal", greenStyle
		case pressureWarning:
			return "warning", yellowStyle
		case pressureCritical:
			return "critical", redStyle
		}
	}
	return "?", dimStyle
}

// formatMemory shows whole MB under 1000 MB and GB with one decimal from there.
func formatMemory(bytes uint64) string {
	if bytes < 1000*bytesPerMB {
		return fmt.Sprintf("%.0f MB", float64(bytes)/bytesPerMB)
	}
	return fmt.Sprintf("%.1f GB", float64(bytes)/bytesPerGB)
}
