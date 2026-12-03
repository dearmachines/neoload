package ui

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
)

func TestInfo(t *testing.T) {
	var buf bytes.Buffer
	Out = &buf
	t.Cleanup(func() { Out = nil })

	Info("hello %s", "world")
	if got := buf.String(); !strings.Contains(got, "hello world") {
		t.Errorf("Info output = %q, want to contain %q", got, "hello world")
	}
}

func TestSuccess(t *testing.T) {
	var buf bytes.Buffer
	Out = &buf
	t.Cleanup(func() { Out = nil })

	Success("done %d", 42)
	if got := buf.String(); !strings.Contains(got, "done 42") {
		t.Errorf("Success output = %q, want to contain %q", got, "done 42")
	}
}

func TestError(t *testing.T) {
	var buf bytes.Buffer
	Err = &buf
	t.Cleanup(func() { Err = nil })

	Error("bad %s", "thing")
	if got := buf.String(); !strings.Contains(got, "bad thing") {
		t.Errorf("Error output = %q, want to contain %q", got, "bad thing")
	}
	if got := buf.String(); !strings.Contains(got, "✗") {
		t.Errorf("Error output = %q, want to contain ✗ prefix", got)
	}
}

func TestTable(t *testing.T) {
	var buf bytes.Buffer
	Out = &buf
	t.Cleanup(func() { Out = nil })

	Table([]string{"NAME", "VALUE"}, [][]string{
		{"foo", "bar"},
		{"baz", "qux"},
	})

	out := buf.String()
	if !strings.Contains(out, "NAME") {
		t.Errorf("table should contain header, got: %s", out)
	}
	if !strings.Contains(out, "foo") {
		t.Errorf("table should contain data, got: %s", out)
	}
	// Should have bordered output.
	if !strings.Contains(out, "│") {
		t.Errorf("table should have vertical border chars, got: %s", out)
	}
	if !strings.Contains(out, "─") {
		t.Errorf("table should have horizontal border chars, got: %s", out)
	}
}

func TestTableSingleRow(t *testing.T) {
	var buf bytes.Buffer
	Out = &buf
	t.Cleanup(func() { Out = nil })

	Table([]string{"A", "B"}, [][]string{{"x", "y"}})
	out := buf.String()
	if !strings.Contains(out, "x") {
		t.Errorf("table should contain row data, got: %s", out)
	}
	if !strings.Contains(out, "│") {
		t.Errorf("table should have border chars, got: %s", out)
	}
}

func TestTableEmpty(t *testing.T) {
	var buf bytes.Buffer
	Out = &buf
	t.Cleanup(func() { Out = nil })

	Table([]string{"A", "B"}, [][]string{})
	if buf.Len() != 0 {
		t.Errorf("empty table should produce no output, got: %s", buf.String())
	}
}

func TestRenderInlineMd(t *testing.T) {
	tests := []struct {
		name  string
		input string
		// We check that formatting markers are removed and text is preserved.
		wantContains    []string
		wantNotContains []string
	}{
		{
			name:            "bold",
			input:           "Install **skills** now",
			wantContains:    []string{"Install", "skills", "now"},
			wantNotContains: []string{"**"},
		},
		{
			name:            "inline code",
			input:           "Use `neoload add` to install",
			wantContains:    []string{"Use", "neoload add", "to install"},
			wantNotContains: []string{"`"},
		},
		{
			name:            "italic",
			input:           "This is *important* info",
			wantContains:    []string{"This is", "important", "info"},
			wantNotContains: []string{"*important*"},
		},
		{
			name:            "link",
			input:           "See [docs](https://example.com) for more",
			wantContains:    []string{"See", "docs", "for more"},
			wantNotContains: []string{"](", "https://example.com"},
		},
		{
			name:         "plain text unchanged",
			input:        "No formatting here",
			wantContains: []string{"No formatting here"},
		},
		{
			name:         "empty string",
			input:        "",
			wantContains: []string{""},
		},
		{
			name:            "mixed formatting",
			input:           "**Invocation:** `/seo $1 $2` where `$1` is the command",
			wantContains:    []string{"Invocation:", "/seo $1 $2", "where", "is the command"},
			wantNotContains: []string{"**", "`"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RenderInlineMd(tt.input)
			for _, want := range tt.wantContains {
				if !strings.Contains(got, want) {
					t.Errorf("RenderInlineMd(%q) = %q, want to contain %q", tt.input, got, want)
				}
			}
			for _, notWant := range tt.wantNotContains {
				if strings.Contains(got, notWant) {
					t.Errorf("RenderInlineMd(%q) = %q, should not contain %q", tt.input, got, notWant)
				}
			}
		})
	}
}

func TestStartSpinnerNonTTY(t *testing.T) {
	var buf bytes.Buffer
	Out = &buf
	t.Cleanup(func() { Out = nil })

	// Out is *bytes.Buffer, not *os.File, so isTTY returns false.
	s := StartSpinner("loading...")
	s.Stop()

	out := buf.String()
	if !strings.Contains(out, "loading...") {
		t.Errorf("spinner should print static message for non-TTY, got: %s", out)
	}
}

// forceColorTTY makes color detection treat any writer as a truecolor
// terminal, so tests can observe styling without a real TTY.
func forceColorTTY(t *testing.T) {
	t.Helper()
	t.Setenv("TTY_FORCE", "1")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
}

func renderAll(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	Out, Err = &buf, &buf
	t.Cleanup(func() { Out, Err = nil, nil })

	Success("done")
	Error("bad")
	Table([]string{"NAME", "DESC"}, [][]string{{"foo", RenderInlineMd("**bold** `code`")}})
	return buf.String()
}

func TestStyledOutputOnColorTerminal(t *testing.T) {
	forceColorTTY(t)
	if out := renderAll(t); !strings.Contains(out, "\x1b[") {
		t.Errorf("expected ANSI styling on a color terminal, got: %q", out)
	}
}

func TestColorOptOutEmitsNoANSI(t *testing.T) {
	tests := []struct{ name, key, value string }{
		{"NO_COLOR=1", "NO_COLOR", "1"},
		{"NO_COLOR=yes", "NO_COLOR", "yes"},
		{"CLICOLOR=0", "CLICOLOR", "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			forceColorTTY(t)
			t.Setenv(tt.key, tt.value)
			out := renderAll(t)
			if strings.Contains(out, "\x1b") {
				t.Errorf("expected ANSI-free output, got: %q", out)
			}
			for _, want := range []string{"✓ done", "✗ bad", "foo", "bold", "code"} {
				if !strings.Contains(out, want) {
					t.Errorf("output %q should contain %q", out, want)
				}
			}
		})
	}
}

func TestCLIColorForceOverridesCLIColorZero(t *testing.T) {
	forceColorTTY(t)
	t.Setenv("CLICOLOR", "0")
	t.Setenv("CLICOLOR_FORCE", "1")
	if out := renderAll(t); !strings.Contains(out, "\x1b[") {
		t.Errorf("CLICOLOR_FORCE=1 should keep styling, got: %q", out)
	}
}

func TestColorProfileDetectedOncePerFile(t *testing.T) {
	forceColorTTY(t)
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	calls := 0
	orig := detectProfile
	detectProfile = func(w io.Writer, env []string) colorprofile.Profile {
		calls++
		return orig(w, env)
	}
	Out = f
	t.Cleanup(func() { Out = nil; detectProfile = orig })

	for range 5 {
		Success("frame")
	}
	if calls != 1 {
		t.Errorf("color profile detected %d times for one file, want 1", calls)
	}
}
