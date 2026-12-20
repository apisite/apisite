package tplfunc

import (
	"fmt"
	"iter"
	"maps"
	"net/url"
	"strconv"
)

// Page represents a pagination link. ID zero marks a gap.
type Page struct {
	ID             int64
	IsPrev, IsNext bool
	Allowed        bool
	Href           string
}

// Pager builds links without modifying the request query. PostgreSQL can
// supply the count as an integer of different widths, text or a JSON number.
func Pager(args url.Values, count any, prefix string, rowsMax, around, edge int64) []Page {
	query := make(url.Values, len(args)+2)
	maps.Copy(query, args)
	lim, off := prefix+"lim", prefix+"off"
	limit, err := strconv.ParseInt(args.Get(lim), 10, 64)
	if err != nil || limit <= 0 || limit == rowsMax {
		limit = max(rowsMax, 1)
		query.Del(lim)
	} else {
		query.Set(lim, strconv.FormatInt(limit, 10))
	}
	offset, err := strconv.ParseInt(args.Get(off), 10, 64)
	if err != nil {
		offset = 0
	}
	n, err := strconv.ParseInt(fmt.Sprint(count), 10, 64)
	if err != nil {
		n = 0
	}
	// Zero-based indices keep even the last page of a bigint count in range.
	last := (max(n, 1) - 1) / limit
	current := min(max(offset, 0)/limit, last)
	link := func(i int64) Page {
		if i == 0 {
			query.Del(off)
		} else {
			query.Set(off, strconv.FormatInt(i*limit, 10))
		}
		return Page{ID: i + 1, Allowed: i != current, Href: "?" + query.Encode()}
	}

	prev, next := link(max(current-1, 0)), link(min(current+1, last))
	prev.IsPrev, next.IsNext = true, true
	pages := []Page{prev}
	around, edge = max(around, 0), min(max(edge, 0), last+1)
	// Merge the two edges and the current window, folding only gaps of
	// two or more pages. Never iterate through a skipped range.
	var cursor int64
	addRange := func(start, end int64) {
		if start-cursor > 1 {
			pages = append(pages, Page{})
			cursor = start
		}
		for ; cursor < end; cursor++ {
			pages = append(pages, link(cursor))
		}
	}
	addRange(0, edge)
	addRange(current-min(around, current), current+1+min(around, last-current))
	addRange(last+1-edge, last+1)
	return append(pages, next)
}

func iterator(first, last int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := first; i <= last; i++ {
			if !yield(i) || i == last {
				return
			}
		}
	}
}

func atoi(s string, fallback int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return n
}
