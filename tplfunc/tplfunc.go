// Package tplfunc implements functions available inside templates
package tplfunc

import (
	"html/template"
	"net/http"

	"github.com/apisite/apitpl/httptpl"
)

// Meta holds template metadata
type Meta struct {
	httptpl.Meta
	JS  []string
	CSS []string
}

// NewMeta returns new initialised Meta struct
func NewMeta(status int, ctype string) *Meta {
	return &Meta{Meta: *httptpl.NewMeta(status, ctype)}
}

// AddJS appends a script path.
func (p *Meta) AddJS(file string) string {
	p.JS = append(p.JS, file)
	return ""
}

// AddCSS appends a stylesheet path.
func (p *Meta) AddCSS(file string) string {
	p.CSS = append(p.CSS, file)
	return ""
}

// SetProtoFuncs registers the application helpers and request prototype.
func SetProtoFuncs(funcs template.FuncMap) {
	funcs["request"] = func() *http.Request { return nil }
	funcs["add"] = func(a, b int) int { return a + b }
	funcs["atoi"] = atoi
	funcs["pager"] = Pager
	funcs["iterator"] = iterator
	funcs["bool"] = func(a bool) string {
		if a {
			return "+"
		}
		return "-"
	}
}

// SetRequestFuncs binds the request for one render.
func SetRequestFuncs(funcs template.FuncMap, req *http.Request) {
	funcs["request"] = func() *http.Request { return req }
}
