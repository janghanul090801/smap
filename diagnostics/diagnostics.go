// Package diagnostics collects generator errors with source positions.
package diagnostics

import (
	"fmt"
	"go/token"
	"sort"
	"strings"
)

// Severity classifies a diagnostic.
type Severity int

const (
	// SeverityError makes generation fail.
	SeverityError Severity = iota
	// SeverityWarning is reported but does not fail generation.
	SeverityWarning
)

// Diagnostic is a single generator message.
type Diagnostic struct {
	Pos      token.Position
	Severity Severity
	Message  string
}

// List accumulates diagnostics.
type List struct {
	items []Diagnostic
}

// Add appends a diagnostic at pos.
func (l *List) Add(pos token.Position, format string, args ...any) {
	l.items = append(l.items, Diagnostic{
		Pos:      pos,
		Severity: SeverityError,
		Message:  fmt.Sprintf(format, args...),
	})
}

// Warn appends a warning at pos.
func (l *List) Warn(pos token.Position, format string, args ...any) {
	l.items = append(l.items, Diagnostic{
		Pos:      pos,
		Severity: SeverityWarning,
		Message:  fmt.Sprintf(format, args...),
	})
}

// Errorf appends an error without a position.
func (l *List) Errorf(format string, args ...any) {
	l.Add(token.Position{}, format, args...)
}

// Append adds all diagnostics from other.
func (l *List) Append(other List) {
	l.items = append(l.items, other.items...)
}

// All returns a sorted copy of the collected diagnostics.
func (l *List) All() []Diagnostic {
	out := make([]Diagnostic, len(l.items))
	copy(out, l.items)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Pos.Filename != b.Pos.Filename {
			return a.Pos.Filename < b.Pos.Filename
		}
		if a.Pos.Line != b.Pos.Line {
			return a.Pos.Line < b.Pos.Line
		}
		if a.Pos.Column != b.Pos.Column {
			return a.Pos.Column < b.Pos.Column
		}
		return a.Message < b.Message
	})
	return out
}

// HasErrors reports whether any diagnostic has error severity.
func (l *List) HasErrors() bool {
	for _, d := range l.items {
		if d.Severity == SeverityError {
			return true
		}
	}
	return false
}

// Empty reports whether no diagnostics were collected.
func (l *List) Empty() bool {
	return len(l.items) == 0
}

// Len returns the number of diagnostics.
func (l *List) Len() int {
	return len(l.items)
}

// Err returns an *Error if any error-severity diagnostic was collected.
func (l *List) Err() error {
	if !l.HasErrors() {
		return nil
	}
	return &Error{Diagnostics: l.All()}
}

// Error formats diagnostics as file:line:column: message lines.
type Error struct {
	Diagnostics []Diagnostic
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString("smap: generation failed")
	for _, d := range e.Diagnostics {
		b.WriteString("\n")
		b.WriteString(Format(d))
	}
	return b.String()
}

// Format renders a single diagnostic.
func Format(d Diagnostic) string {
	prefix := ""
	if d.Severity == SeverityWarning {
		prefix = "warning: "
	}
	msg := prefix + d.Message
	if !d.Pos.IsValid() {
		return msg
	}
	return fmt.Sprintf("%s:%d:%d: %s", d.Pos.Filename, d.Pos.Line, d.Pos.Column, msg)
}
