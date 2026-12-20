package tplfunc

import (
	"encoding/json"
	"errors"
	"html/template"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/apisite/apitpl"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssets(t *testing.T) {
	m := NewMeta(200, "text/html")
	require.Empty(t, m.AddJS("main.js"))
	require.Empty(t, m.AddCSS("app.css"))
	m.AddCSS("list.css")
	require.Equal(t, []string{"main.js"}, m.JS)
	require.Equal(t, []string{"app.css", "list.css"}, m.CSS)
}

func TestPager(t *testing.T) {
	for _, lim := range []string{"bad", "0", "-3", "10", ""} {
		args := url.Values{"x_lim": {lim}, "x_off": {"-10"}, "q": {"a b"}}
		before := args.Encode()
		pages := Pager(args, 25, "x_", 10, 1, 1)
		assert.Equal(t, before, args.Encode())
		assert.False(t, pages[0].Allowed)
		assert.Equal(t, "?q=a+b&x_off=10", pages[len(pages)-1].Href)
	}
	assert.NotEmpty(t, Pager(nil, 3, "", 0, 1, 1))
	for _, count := range []any{nil, "invalid", "9223372036854775808"} {
		assert.Equal(t, Pager(nil, 0, "", 10, 1, 1), Pager(nil, count, "", 10, 1, 1))
	}
	rows := Pager(url.Values{"lim": {"5"}, "off": {"500"}}, 10, "", 10, 1, 1)
	assert.Equal(t, "?lim=5", rows[0].Href)
	assert.False(t, rows[len(rows)-1].Allowed)
}

func TestTemplateHelpers(t *testing.T) {
	funcs := template.FuncMap{}
	SetProtoFuncs(funcs)
	require.NotContains(t, funcs, "HTML")
	require.NotContains(t, funcs, "interator")
	tpl, err := template.New("helpers").Funcs(funcs).Parse(`{{.AddJS "main.js"}}{{.AddCSS "app.css"}}{{range iterator 2 4}}{{.}}{{end}}/{{add (atoi "x" 5) (atoi "6" 0)}}/{{bool true}}{{bool false}}`)
	require.NoError(t, err)
	page := NewMeta(200, "text/html")
	var out strings.Builder
	require.NoError(t, tpl.Execute(&out, page))
	require.Equal(t, "234/11/&#43;-", out.String())
	require.Equal(t, []string{"main.js"}, page.JS)
	require.Equal(t, []string{"app.css"}, page.CSS)
}

func TestRequestFuncs(t *testing.T) {
	proto := template.FuncMap{}
	SetProtoFuncs(proto)
	require.Nil(t, proto["request"].(func() *http.Request)())
	tpl, err := template.New("request").Funcs(proto).Parse(`{{request.URL.Path}}`)
	require.NoError(t, err)
	for _, path := range []string{"/first", "/second"} {
		page, err := tpl.Clone()
		require.NoError(t, err)
		funcs := template.FuncMap{}
		SetRequestFuncs(funcs, httptest.NewRequest("GET", path, nil))
		var out strings.Builder
		require.NoError(t, page.Funcs(funcs).Execute(&out, nil))
		require.Equal(t, path, out.String())
	}
}

func TestPagerWindows(t *testing.T) {
	for _, count := range []any{int16(200), int32(200), int64(200), json.Number("200"), "200"} {
		pages := Pager(url.Values{"off": {"90"}}, count, "", 10, 1, 2)
		var ids []int64
		for _, p := range pages {
			ids = append(ids, p.ID)
			if p.ID == 0 {
				require.False(t, p.Allowed)
				require.Empty(t, p.Href)
			}
		}
		require.Equal(t, []int64{9, 1, 2, 0, 9, 10, 11, 0, 19, 20, 11}, ids)
		require.False(t, pages[5].Allowed)
		require.Equal(t, "?off=80", pages[0].Href)
	}
	pages := Pager(url.Values{"off": {"9223372036854775807"}}, int64(math.MaxInt64), "", 1, 1, 1)
	require.False(t, pages[len(pages)-1].Allowed)
	require.Equal(t, int64(math.MaxInt64), pages[len(pages)-1].ID)
}

func TestPageControls(t *testing.T) {
	page := NewMeta(http.StatusNotImplemented, "text/plain")
	require.Equal(t, 501, page.Status())
	require.Empty(t, page.ErrorMessage())
	page.SetError(errors.New("external"))
	require.Equal(t, "external", page.ErrorMessage())
	_, err := page.Raise(409, false, "continue")
	require.NoError(t, err)
	require.Equal(t, 409, page.Status())
	require.Equal(t, "continue", page.ErrorMessage())
	_, err = page.Raise(406, true, "abort")
	var raised *apitpl.RaisedError
	require.ErrorAs(t, err, &raised)
	require.Equal(t, 406, page.Status())
	require.Equal(t, "abort", raised.Message)
	require.Equal(t, "abort", page.ErrorMessage())
	_, err = page.RedirectFound("/redirect")
	require.ErrorIs(t, err, apitpl.ErrRedirect)
	require.Equal(t, "/redirect", page.Location())
}

func TestPagerKeepsBothEdges(t *testing.T) {
	// At the first page the current window is narrower than the left edge.
	for _, tc := range []struct {
		count int
		want  []int64
	}{
		{5, []int64{1, 2, 3, 4, 5}},
		{6, []int64{1, 2, 0, 5, 6}},
	} {
		pages := Pager(nil, tc.count, "", 1, 0, 2)
		var ids []int64
		for _, page := range pages[1 : len(pages)-1] {
			ids = append(ids, page.ID)
		}
		require.Equal(t, tc.want, ids)
	}
}
