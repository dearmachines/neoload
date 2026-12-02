package ui

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"sync"
	"time"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/charmbracelet/colorprofile"
	"golang.org/x/term"
)

// Out and Err are the output writers; override in tests.
var Out io.Writer = os.Stdout
var Err io.Writer = os.Stderr

// detectProfile is swapped out in tests.
var detectProfile = colorprofile.Detect

var (
	profileMu sync.Mutex
	profiles  = map[*os.File]colorprofile.Profile{}
)

// styled wraps w so that ANSI sequences are downsampled, or stripped
// entirely, to match what w supports. All styled output must go through it.
func styled(w io.Writer) io.Writer {
	return &colorprofile.Writer{Forward: w, Profile: profileFor(w)}
}

// profileFor returns the color profile for w. Detection can shell out to
// `tmux info`, so the result is cached per file rather than repeated on every
// write.
func profileFor(w io.Writer) colorprofile.Profile {
	if colorDisabled() {
		return colorprofile.NoTTY
	}
	f, ok := w.(*os.File)
	if !ok {
		return detectProfile(w, os.Environ())
	}
	profileMu.Lock()
	defer profileMu.Unlock()
	p, ok := profiles[f]
	if !ok {
		p = detectProfile(f, os.Environ())
		profiles[f] = p
	}
	return p
}

// colorDisabled reports whether the user opted out of styled output: any
// non-empty NO_COLOR, or CLICOLOR=0 unless CLICOLOR_FORCE overrides it.
// Opting out removes all ANSI styling, text decoration included.
func colorDisabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return true
	}
	force := os.Getenv("CLICOLOR_FORCE")
	forced := force != "" && force != "0"
	return os.Getenv("CLICOLOR") == "0" && !forced
}

// Info prints an informational message to stdout.
func Info(format string, args ...any) {
	fmt.Fprintf(Out, format+"\n", args...)
}

// Success prints a success message with a green ✓ prefix.
func Success(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	prefix := lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Bold(true).Render("✓")
	fmt.Fprintf(styled(Out), "%s %s\n", prefix, msg)
}

// Error prints an error message with a red ✗ prefix to stderr.
func Error(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	prefix := lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true).Render("✗")
	fmt.Fprintf(styled(Err), "%s %s\n", prefix, msg)
}

// Table renders a bordered table with a styled header.
func Table(headers []string, rows [][]string) {
	if len(rows) == 0 {
		return
	}

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("245")).PaddingLeft(1).PaddingRight(1)
	cellStyle := lipgloss.NewStyle().PaddingLeft(1).PaddingRight(1)

	t := table.New().
		Headers(headers...).
		Rows(rows...).
		Border(lipgloss.NormalBorder()).
		BorderRow(true).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("238"))).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return headerStyle
			}
			return cellStyle
		})

	if w := termWidth(Out); w > 0 {
		t = t.Width(w)
	}

	fmt.Fprintln(styled(Out), t.String())
}

var (
	reCode   = regexp.MustCompile("`([^`]+)`")
	reBold   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reItalic = regexp.MustCompile(`\*([^*]+)\*`)
	reLink   = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
)

// RenderInlineMd renders inline markdown formatting (bold, italic, code, links)
// as ANSI-styled text for terminal display. The result always carries ANSI
// sequences; print it with Table so they are stripped when the destination is
// not a color terminal.
func RenderInlineMd(s string) string {
	boldStyle := lipgloss.NewStyle().Bold(true)
	italicStyle := lipgloss.NewStyle().Italic(true)
	codeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("203"))

	// Order matters: code first, then bold (** before *), then italic, then links.
	s = reCode.ReplaceAllStringFunc(s, func(m string) string {
		return codeStyle.Render(reCode.FindStringSubmatch(m)[1])
	})
	s = reBold.ReplaceAllStringFunc(s, func(m string) string {
		return boldStyle.Render(reBold.FindStringSubmatch(m)[1])
	})
	s = reItalic.ReplaceAllStringFunc(s, func(m string) string {
		return italicStyle.Render(reItalic.FindStringSubmatch(m)[1])
	})
	s = reLink.ReplaceAllStringFunc(s, func(m string) string {
		return reLink.FindStringSubmatch(m)[1]
	})
	return s
}

// Spinner displays an animated spinner in TTY mode.
type Spinner struct {
	stop     chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

// StartSpinner begins a spinner with the given message.
// In non-TTY mode, prints the message as static text.
func StartSpinner(msg string) *Spinner {
	s := &Spinner{
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}
	if isTTY(Out) {
		go s.animate(msg)
	} else {
		Info(msg)
		close(s.done)
	}
	return s
}

// Stop ends the spinner animation and clears the line.
func (s *Spinner) Stop() {
	s.stopOnce.Do(func() { close(s.stop) })
	<-s.done
}

func (s *Spinner) animate(msg string) {
	defer close(s.done)
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	i := 0
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()

	spinStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("5"))
	out := styled(Out)

	for {
		select {
		case <-s.stop:
			fmt.Fprintf(Out, "\r\033[K")
			return
		case <-ticker.C:
			fmt.Fprintf(out, "\r%s %s", spinStyle.Render(frames[i%len(frames)]), msg)
			i++
		}
	}
}

func isTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

// termWidth returns the terminal width, or 0 if not a TTY.
func termWidth(w io.Writer) int {
	f, ok := w.(*os.File)
	if !ok {
		return 0
	}
	width, _, err := term.GetSize(int(f.Fd()))
	if err != nil {
		return 0
	}
	return width
}
