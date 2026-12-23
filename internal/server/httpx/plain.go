package httpx

import (
	"bytes"
	_ "embed"
	"html/template"
	"net/http"
)

const plainCSP = "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'"

//go:embed plain.html
var plainHTML string

// PlainPage is a page that the server draws without the app, in the look of the app; body is the template of what it says.
func PlainPage(body string) *template.Template {
	page := template.Must(template.New("plain").Parse(plainHTML))
	template.Must(page.New("body").Parse(body))
	return page
}

func plainBytes(body string) []byte {
	var b bytes.Buffer
	if err := PlainPage(body).Execute(&b, nil); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// WritePlain answers with a plain page that runs no script and is kept by nobody.
func WritePlain(w http.ResponseWriter, status int, page *template.Template, data any) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", plainCSP)
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = page.Execute(w, data)
}
