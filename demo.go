package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Replace only the HTTP transport so the demo exercises the live parsers.
type demoTransport struct{}

func (demoTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	path := req.URL.Path
	q := req.URL.Query()
	var data any
	switch {
	case path == "/keywordstool":
		var words []row
		for _, hint := range strings.Split(q.Get("hintKeywords"), ",") {
			pc, mobile := any(120), any("< 10")
			switch hint {
			case "원두":
				pc, mobile = 0, 40
			case "콜드브루":
				pc, mobile = "<10", "< 10"
			case "누락":
				mobile = nil
			case "미반환":
				continue
			}
			words = append(words, row{"relKeyword": hint, "monthlyPcQcCnt": pc, "monthlyMobileQcCnt": mobile, "compIdx": "중간"})
			words = append(words, row{"relKeyword": hint + "추천", "monthlyPcQcCnt": 37, "monthlyMobileQcCnt": "<10", "compIdx": "높음"})
		}
		if words == nil {
			words = []row{}
		}
		data = row{"keywordList": words}
	case path == "/ncc/campaigns":
		data = []row{{"nccCampaignId": "demo-1", "name": "원두 정기배송", "campaignTp": "WEB_SITE", "status": "ELIGIBLE"}}
	case path == "/stats":
		var dates map[string]string
		json.Unmarshal([]byte(q.Get("timeRange")), &dates)
		start, _ := time.Parse(time.DateOnly, dates["since"])
		end, _ := time.Parse(time.DateOnly, dates["until"])
		days := int(end.Sub(start).Hours()/24) + 1
		values := func(n int) row {
			return row{"impCnt": 100 * n, "clkCnt": 5 * n, "salesAmt": 1100 * n, "ccnt": n, "convAmt": 5500 * n, "ctr": 5, "cpc": 220, "ror": 500, "crto": 20, "cpConv": 1100}
		}
		items := []row{}
		if q.Get("timeIncrement") == "1" {
			for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
				one := values(1)
				one["dateStart"] = d.Format(time.DateOnly)
				one["dateEnd"] = one["dateStart"]
				items = append(items, one)
			}
		} else {
			sum := values(days)
			sum["id"] = q.Get("id")
			if dim := q.Get("breakdown"); dim != "" {
				part := values(days)
				part["name"] = map[string]string{"pcMblTp": "PC", "dayw": "Monday", "hh24": "10", "regnNo": "서울"}[dim]
				sum["breakdowns"] = []row{part}
			}
			items = append(items, sum)
		}
		data = row{"data": items, "summary": row{"dateStart": dates["since"], "dateEnd": dates["until"]}}
	case path == "/stat-reports" && req.Method == "POST":
		var input map[string]string
		json.NewDecoder(req.Body).Decode(&input)
		data = row{"reportJobId": json.Number(input["statDt"]), "status": "REGIST", "statDt": input["statDt"]}
	case strings.HasPrefix(path, "/stat-reports/"):
		id := strings.TrimPrefix(path, "/stat-reports/")
		data = row{"reportJobId": id, "status": "BUILT", "statDt": id, "downloadUrl": origin + "/report-download?demo=" + id}
	case path == "/report-download":
		return response(200, "demo\t"+q.Get("demo")+"\t원두 정기배송\t100\t5\t1100\n"), nil
	default:
		return nil, fmt.Errorf("unknown demo path")
	}
	b, e := json.Marshal(data)
	return response(200, string(b)), e
}
func response(status int, s string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(s)), Header: make(http.Header)}
}
