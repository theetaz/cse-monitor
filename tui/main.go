// Command tui is the keyboard-driven terminal client for the CSE monitor
// backend: market tape, sector indices, screener, stock detail, watchlists,
// portfolio, alerts and the news/announcements wire.
//
// Environment:
//
//	CSE_API_URL       backend base URL (default http://localhost:8090)
//	CSE_SESSION       optional cse_session cookie value to use a signed-in session
//	CSE_SESSION_FILE  where the guest session is kept (default: user config dir)
package main

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	apiBase := os.Getenv("CSE_API_URL")
	if apiBase == "" {
		apiBase = "http://localhost:8090"
	}
	sessionFile := os.Getenv("CSE_SESSION_FILE")
	if sessionFile == "" {
		sessionFile = defaultSessionFile()
	}
	c := newClient(strings.TrimRight(apiBase, "/"), os.Getenv("CSE_SESSION"), sessionFile)
	if _, err := tea.NewProgram(newModel(c), tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "tui error: %v\n", err)
		os.Exit(1)
	}
}
