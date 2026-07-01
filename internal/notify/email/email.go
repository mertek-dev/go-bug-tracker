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
	"html/template"
	texttemplate "text/template"
)

//go:embed templates
var files embed.FS

// AppName brands the header/footer. Kept here (not user-configurable yet) so the
// templates need no per-render branding data.
const AppName = "Go Bug Tracker"

// MetaRow is an optional label/value line shown under the body (e.g. "Culprit").
type MetaRow struct {
	Label string
	Value string
}

// Notification is the content of one email. Empty fields are omitted from the
// rendered output, so the same template serves a bare reset link and a
// meta-rich issue alert alike.
type Notification struct {
	Preheader   string    // hidden inbox-preview text
	Heading     string    // card title, e.g. "Reset your password"
	Body        string    // lead paragraph
	Meta        []MetaRow // optional key/value rows
	ButtonLabel string    // CTA label (button omitted when ButtonURL is empty)
	ButtonURL   string
	Footnote    string // small muted note under the button
}

var (
	htmlTmpl = template.Must(template.New("email").
			Funcs(template.FuncMap{"appName": appName}).
			ParseFS(files, "templates/*.html.tmpl"))
	textTmpl = texttemplate.Must(texttemplate.New("email").
			Funcs(texttemplate.FuncMap{"appName": appName}).
			ParseFS(files, "templates/*.txt.tmpl"))
)

func appName() string { return AppName }

// Render returns the HTML and plain-text bodies for a notification.
func Render(n Notification) (html, text string, err error) {
	var hb, tb bytes.Buffer
	if err = htmlTmpl.ExecuteTemplate(&hb, "notification.html.tmpl", n); err != nil {
		return "", "", err
	}
	if err = textTmpl.ExecuteTemplate(&tb, "notification.txt.tmpl", n); err != nil {
		return "", "", err
	}
	return hb.String(), tb.String(), nil
}
