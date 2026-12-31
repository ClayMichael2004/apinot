package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ClayMichael2004/apinot/internal/engine"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/translator"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-isatty"
)

var (
	// Colors
	green  = lipgloss.Color("#10B981")
	yellow = lipgloss.Color("#F59E0B")
	red    = lipgloss.Color("#EF4444")
	gray   = lipgloss.Color("#6B7280")
	blue   = lipgloss.Color("#3B82F6")

	// Styles
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#2563EB")).Padding(0, 1)
	cardStyle  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(blue).Padding(1, 2)
	okStyle    = lipgloss.NewStyle().Foreground(green).Bold(true)
	warnStyle  = lipgloss.NewStyle().Foreground(yellow).Bold(true)
	critStyle  = lipgloss.NewStyle().Foreground(red).Bold(true)
	metaStyle  = lipgloss.NewStyle().Foreground(gray)
)

// ShouldUseColor reports whether styled output should be used: false when
// NO_COLOR is set (to any value, including empty) or when stdout is not a
// terminal. Table rendering and CLI banners share this single check.
func ShouldUseColor() bool {
	if _, noColor := os.LookupEnv("NO_COLOR"); noColor {
		return false
	}
	return isatty.IsTerminal(os.Stdout.Fd()) || isatty.IsCygwinTerminal(os.Stdout.Fd())
}

// RenderTable renders results in a formatted terminal table or falls back to plain text.
func RenderTable(res *engine.EngineResult) {
	if len(res.Results) == 0 {
		fmt.Println("No active provider credentials detected in .env or environment.")
		fmt.Println("Run `apinot init` to set up your configuration, or add keys to .env.")
		return
	}

	if !ShouldUseColor() {
		renderPlain(res)
		return
	}

	renderStyled(res)
}

func renderStyled(res *engine.EngineResult) {
	fmt.Println()
	fmt.Printf("⚡ apinot API Health & Quota Monitor (completed in %v)\n\n", res.Duration.Round(time.Millisecond))

	// Header
	header := fmt.Sprintf("%-24s  %-18s  %-40s  %-10s  %-8s", "PROVIDER", "CATEGORY", "STATUS / BALANCE", "HEALTH", "LATENCY")
	fmt.Println(lipgloss.NewStyle().Bold(true).Foreground(gray).Render(header))
	fmt.Println(lipgloss.NewStyle().Foreground(gray).Render(strings.Repeat("─", len(header))))

	for _, r := range res.Results {
		name := fmt.Sprintf("%-24s", truncate(r.Name, 24))
		cat := fmt.Sprintf("%-18s", truncate(r.Category, 18))
		val := fmt.Sprintf("%-40s", truncate(r.Value, 40))
		lat := fmt.Sprintf("%-8s", r.Latency.Round(time.Millisecond).String())

		var healthBadge string
		switch r.Status {
		case model.StatusOK:
			healthBadge = okStyle.Render("🟢 OK     ")
		case model.StatusWarn:
			healthBadge = warnStyle.Render("🟡 WARN   ")
		case model.StatusCritical:
			healthBadge = critStyle.Render("🔴 FAIL   ")
		case model.StatusUnverified:
			healthBadge = metaStyle.Render("⚪ UNVERIF")
		default:
			healthBadge = metaStyle.Render("⚪ UNKNOWN")
		}

		fmt.Printf("%s  %s  %s  %s  %s\n", name, cat, val, healthBadge, metaStyle.Render(lat))
		if r.Details != "" && r.Status != model.StatusOK {
			fmt.Printf("  └─ %s\n", metaStyle.Render(r.Details))
		}
		if r.Error != "" {
			fmt.Printf("  └─ %s\n", critStyle.Render(r.Error))
		}
		if r.Suggestion != "" {
			fmt.Printf("  └─ %s\n", metaStyle.Render("Fix: "+r.Suggestion))
		}
	}

	fmt.Println(lipgloss.NewStyle().Foreground(gray).Render(strings.Repeat("─", len(header))))

	summary := formatSummaryLine(res)
	if res.CritCount > 0 {
		fmt.Println(critStyle.Render(summary))
	} else if res.WarnCount > 0 || res.UnknownCount > 0 {
		fmt.Println(warnStyle.Render(summary))
	} else if res.OKCount > 0 {
		fmt.Println(okStyle.Render(summary))
	} else {
		fmt.Println(metaStyle.Render(summary))
	}
	fmt.Println()
}

func formatSummaryLine(res *engine.EngineResult) string {
	parts := []string{
		fmt.Sprintf("Total: %d", res.Total),
		fmt.Sprintf("OK: %d", res.OKCount),
		fmt.Sprintf("Warnings: %d", res.WarnCount),
		fmt.Sprintf("Critical: %d", res.CritCount),
	}
	if res.UnverifiedCount > 0 {
		parts = append(parts, fmt.Sprintf("Unverified: %d", res.UnverifiedCount))
	}
	if res.UnknownCount > 0 {
		parts = append(parts, fmt.Sprintf("Unknown: %d", res.UnknownCount))
	}
	return strings.Join(parts, " | ")
}

func renderPlain(res *engine.EngineResult) {
	fmt.Printf("apinot Check (%d providers in %v)\n", res.Total, res.Duration.Round(time.Millisecond))
	for _, r := range res.Results {
		fmt.Printf("[%s] %s (%s): %s (%v)\n", r.Status, r.Name, r.Category, r.Value, r.Latency.Round(time.Millisecond))
		if r.Details != "" && r.Status != model.StatusOK {
			fmt.Printf("  Details: %s\n", r.Details)
		}
		if r.Error != "" {
			fmt.Printf("  Error: %s\n", r.Error)
		}
		if r.Suggestion != "" {
			fmt.Printf("  Fix: %s\n", r.Suggestion)
		}
	}
	fmt.Println(formatSummaryLine(res))
}

// RenderJSON outputs the full result as formatted JSON.
func RenderJSON(res *engine.EngineResult) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

// RenderExplanation renders a clean diagnostic card for `apinot explain`.
func RenderExplanation(rule *translator.Rule, rawInput string) {
	if rule == nil {
		return
	}
	if !ShouldUseColor() {
		fmt.Printf("[%s] %s\n", rule.Provider, rule.Title)
		fmt.Printf("  What Happened: %s\n", rule.Explanation)
		fmt.Printf("  How to Fix: %s\n\n", rule.Action)
		return
	}

	header := titleStyle.Render(fmt.Sprintf(" 🔍 %s ", rule.Provider))
	title := lipgloss.NewStyle().Bold(true).Render(rule.Title)

	causeHeader := lipgloss.NewStyle().Bold(true).Foreground(yellow).Render("💡 What Happened:")
	actionHeader := lipgloss.NewStyle().Bold(true).Foreground(green).Render("🛠️ How to Fix:")

	content := fmt.Sprintf("%s\n\n%s\n%s\n\n%s\n%s",
		title,
		causeHeader,
		rule.Explanation,
		actionHeader,
		rule.Action,
	)

	fmt.Println()
	fmt.Println(header)
	fmt.Println(cardStyle.Render(content))
	fmt.Println()
}

func truncate(str string, length int) string {
	if length <= 0 {
		return ""
	}
	runes := []rune(str)
	if len(runes) <= length {
		return str
	}
	if length <= 3 {
		return string(runes[:length])
	}
	return string(runes[:length-3]) + "..."
}
