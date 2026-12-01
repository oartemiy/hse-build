package httpapi

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
)

//go:embed templates/*.html
var templatesFS embed.FS

// Шаблоны получают DTO, а не доменные структуры: представление зависит
// от внешнего контракта, а не от внутренностей.
var (
	funcs = template.FuncMap{
		"statusClass": func(s string) string {
			switch s {
			case "SUCCESS":
				return "ok"
			case "FAILED":
				return "fail"
			}
			return "pending"
		},
		"size": humanSize,
	}
	cardTmpl      = parse("card.html")
	dashboardTmpl = parse("dashboard.html")
	indexTmpl     = parse("index.html")
	errorTmpl     = parse("error.html")
)

func parse(name string) *template.Template {
	return template.Must(template.New(name).Funcs(funcs).ParseFS(templatesFS, "templates/layout.html", "templates/"+name))
}

// renderHTML рендерит в буфер, чтобы при ошибке шаблона не отдать полстраницы с кодом 200.
func renderHTML(w http.ResponseWriter, t *template.Template, data any) {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", data); err != nil {
		slog.Error("render template", "template", t.Name(), "err", err)
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f МБ", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f КБ", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d Б", n)
}
