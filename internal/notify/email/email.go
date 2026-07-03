// Package email renders transactional/alert emails from a single reusable
// component set. One "notification" template (composed from header/footer/button
// partials via Go's html|text/template) drives every message — password resets,
// issue alerts, monitor alerts, mentions — so the look stays consistent and the
// components are shared. Each render produces BOTH an HTML body (table-based,
// fully inline-styled so it survives legacy clients like Outlook) and a
// plain-text fallback, which the sender ships as multipart/alternative.
package email

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"strconv"
	texttemplate "text/template"
)

//go:embed templates
var files embed.FS

// AppName brands the header/footer. Kept here (not user-configurable yet) so the
// templates need no per-render branding data.
const AppName = "Go Bug Tracker"

// logoURLValue is the absolute URL of the mascot shown in the email header. Set
// once at startup (SetLogoURL) from the app's public base URL. Email clients
// strip data: URIs, so the logo must be hosted; when unset the header falls back
// to a text badge.
var logoURLValue string

// SetLogoURL points the email header at the hosted mascot (e.g.
// "https://bugs.example.com/favicon-192.png"). Call once at startup.
func SetLogoURL(u string) { logoURLValue = u }

func logoURL() string { return logoURLValue }

// MetaRow is an optional label/value line shown under the body (e.g. "Culprit").
type MetaRow struct {
	Label string
	Value string
}

// Frame is one rendered stack frame for the exception block. Location is the
// pre-formatted "file:line" (or module) string; InApp highlights app frames.
type Frame struct {
	Function string
	Location string
	InApp    bool
}

// Notification is the content of one email. Empty fields are omitted from the
// rendered output, so the same template serves a bare reset link and a
// meta-rich issue alert alike.
type Notification struct {
	Locale      string    // message locale for static template labels (e.g. "vi")
	Preheader   string    // hidden inbox-preview text
	Heading     string    // card title, e.g. "Reset your password"
	Body        string    // lead paragraph
	Meta        []MetaRow // optional key/value rows
	ButtonLabel string    // CTA label (button omitted when ButtonURL is empty)
	ButtonURL   string
	Footnote    string // small muted note under the button

	// Exception detail (issue alerts). All optional.
	ExceptionType  string  // e.g. "KeyError"
	ExceptionValue string  // exception message
	Frames         []Frame // crashing frame first
	FramesNote     string  // e.g. "3 more frames not shown"
	Tags           []MetaRow
}

// funcs are shared by the HTML and text templates: branding plus small
// number/percent/duration formatters used by the weekly report.
var funcs = map[string]any{
	"appName": appName,
	"logoURL": logoURL,
	"num":     formatInt,
	"pct":     formatPct,
	"ms":      formatMs,
	"t":       T, // {{t $.Locale "key"}}
}

// Report is the content of a weekly digest email. Numbers cover the reported
// week; CrashFree uses -1 for "no session data".
type Report struct {
	Locale    string // message locale for static template labels (e.g. "vi")
	Preheader string
	Heading   string
	Period    string // human-readable range, e.g. "Jun 23 – Jun 30, 2026"

	Events       int64
	Transactions int64
	NewIssues    int64
	Unresolved   int64
	CrashFree    float64

	Breakdown []ReportSegment // issue-status stacked bar (segments sum to 100%)
	Volume    []ReportBar     // daily event-volume column bar chart
	Projects  []ReportProject
	TopIssues []ReportIssue
	TopTxns   []ReportTxn

	ButtonLabel string
	ButtonURL   string
}

// ReportSegment is one slice of the issue-status stacked bar. Pct is the segment
// width (0–100); the segments in a report sum to 100.
type ReportSegment struct {
	Label string
	Count int64
	Pct   int
	Color string
}

// ReportBar is one column of the daily event-volume bar chart. HeightPx is the
// pre-scaled bar height in pixels (0 when the day had no events); Color is the
// bar's hex fill.
type ReportBar struct {
	Label    string
	Count    int64
	HeightPx int
	Color    string
}

// ReportProject is one per-project row of the weekly report. BarPct is the
// horizontal bar width (0–100) relative to the busiest project; Color is the
// bar's hex fill.
type ReportProject struct {
	Name       string
	Events     int64
	Unresolved int64
	CrashFree  float64
	BarPct     int
	Color      string
}

// ReportIssue is one of the week's highest-volume issues.
type ReportIssue struct {
	Title string
	Level string
	Count int64
	URL   string
}

// ReportTxn is one of the week's slowest transactions (by p95).
type ReportTxn struct {
	Transaction string
	Op          string
	P95Ms       float64
}

var (
	htmlTmpl = template.Must(template.New("email").
			Funcs(funcs).
			ParseFS(files, "templates/*.html.tmpl"))
	textTmpl = texttemplate.Must(texttemplate.New("email").
			Funcs(funcs).
			ParseFS(files, "templates/*.txt.tmpl"))
)

func appName() string { return AppName }

// formatInt renders an integer with thousands separators (e.g. 12,345).
func formatInt(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := ""
	if len(s) > 0 && s[0] == '-' {
		neg, s = "-", s[1:]
	}
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return neg + string(out)
}

// formatPct renders a percentage, or "—" for the -1 "no data" sentinel.
func formatPct(v float64) string {
	if v < 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", v)
}

// formatMs renders a millisecond duration as "307ms" or "1.24s".
func formatMs(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%.2fs", v/1000)
	}
	return fmt.Sprintf("%.0fms", v)
}

// Render returns the HTML and plain-text bodies for a notification.
func Render(n Notification) (html, text string, err error) {
	return renderPair("notification", n)
}

// RenderReport returns the HTML and plain-text bodies for a weekly report.
func RenderReport(r Report) (html, text string, err error) {
	return renderPair("report", r)
}

func renderPair(name string, data any) (html, text string, err error) {
	var hb, tb bytes.Buffer
	if err = htmlTmpl.ExecuteTemplate(&hb, name+".html.tmpl", data); err != nil {
		return "", "", err
	}
	if err = textTmpl.ExecuteTemplate(&tb, name+".txt.tmpl", data); err != nil {
		return "", "", err
	}
	return hb.String(), tb.String(), nil
}
