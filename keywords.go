package main

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var lowCount = regexp.MustCompile(`^<\s*10$`)
var wholeCount = regexp.MustCompile(`^([0-9]+|[0-9]{1,3}(,[0-9]{3})+)$`)

func bounds(raw any) (int64, int64, bool) {
	value := strings.TrimSpace(fmt.Sprint(raw))
	if lowCount.MatchString(value) {
		return 0, 9, true
	}
	if !wholeCount.MatchString(value) {
		return 0, 0, false
	}
	n, e := strconv.ParseInt(strings.ReplaceAll(value, ",", ""), 10, 64)
	return n, n, e == nil
}

type keyword struct {
	Name        string  `json:"relKeyword"`
	PC          any     `json:"monthlyPcQcCnt"`
	Mobile      any     `json:"monthlyMobileQcCnt"`
	Competition *string `json:"compIdx"`
}

func (k keyword) fill(v row) {
	v["relKeyword"] = k.Name
	v["monthlyPcQcCnt"] = k.PC
	v["monthlyMobileQcCnt"] = k.Mobile
	if k.Competition != nil {
		v["compIdx"] = *k.Competition
	}
	a, b, pc := bounds(k.PC)
	c, d, mob := bounds(k.Mobile)
	if pc && mob && b <= math.MaxInt64-d {
		v["totalMin"] = a + c
		v["totalMax"] = b + d
	} else {
		v["error"] = "incomplete_counts"
	}
}

func (r *result) keywords(c *client, o options) {
	r.columns = []string{"input", "query", "relKeyword", "monthlyPcQcCnt", "monthlyMobileQcCnt", "compIdx", "totalMin", "totalMax", "error"}
	// Compare up to five hints together. Query related terms per seed for attribution.
	related := o.cmd == "keywords related"
	size := 5
	if related {
		size = 1
	}
	type entry struct {
		raw, query string
		rows       []row
	}
	entries := make([]entry, len(o.words))
	var unique []string
	group := map[string][]*entry{}
	for i, word := range o.words {
		query := word
		if o.strip {
			query = strings.Join(strings.Fields(word), "")
		}
		item := &entries[i]
		item.raw = word
		item.query = query
		if query == "" || strings.Contains(query, ",") || strings.IndexFunc(query, unicode.IsSpace) >= 0 || strings.IndexFunc(query, unicode.IsControl) >= 0 {
			item.rows = []row{{"input": word, "error": "invalid_keyword"}}
			continue
		}
		key := strings.ToUpper(query)
		if group[key] == nil {
			unique = append(unique, query)
		}
		group[key] = append(group[key], item)
	}
	for start := 0; start < len(unique); start += size {
		hints := unique[start:min(start+size, len(unique))]
		var data struct {
			List []keyword `json:"keywordList"`
		}
		e := c.read("GET", "/keywordstool", url.Values{"showDetail": {"1"}, "hintKeywords": {strings.Join(hints, ",")}}, nil, &data)
		for _, hint := range hints {
			for _, item := range group[strings.ToUpper(hint)] {
				makeRow := func() row { return row{"input": item.raw, "query": item.query} }
				if e == nil {
					for _, k := range data.List {
						if k.Name == "" || (!related && !strings.EqualFold(k.Name, item.query)) {
							continue
						}
						v := makeRow()
						k.fill(v)
						item.rows = append(item.rows, v)
						if !related {
							break
						}
					}
				}
				if len(item.rows) == 0 {
					v := makeRow()
					v["error"] = "not_returned"
					if e != nil {
						v["error"] = e.Error()
					} else if data.List == nil {
						v["error"] = "invalid_response"
					}
					item.rows = []row{v}
				}
			}
		}
	}
	for _, item := range entries {
		r.Rows = append(r.Rows, item.rows...)
	}
}
