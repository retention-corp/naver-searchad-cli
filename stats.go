package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

var kst = time.FixedZone("Asia/Seoul", 9*3600)
var entityID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var metrics = strings.Fields("impCnt clkCnt salesAmt ctr cpc avgRnk ccnt recentAvgRnk recentAvgCpc pcNxAvgRnk mblNxAvgRnk crto convAmt ror cpConv viewCnt purchaseCcnt purchaseConvAmt purchaseRor")
var reportTypes = strings.Fields("AD AD_DETAIL AD_CONVERSION AD_CONVERSION_DETAIL ADEXTENSION ADEXTENSION_CONVERSION EXPKEYWORD SHOPPINGKEYWORD_DETAIL SHOPPINGKEYWORD_CONVERSION_DETAIL SHOPPINGBRANDPRODUCT SHOPPINGBRANDPRODUCT_CONVERSION CRITERION CRITERION_CONVERSION")

func (o options) validateDates(now time.Time) error {
	since, e1 := time.ParseInLocation(time.DateOnly, o.since, kst)
	until, e2 := time.ParseInLocation(time.DateOnly, o.until, kst)
	today, _ := time.ParseInLocation(time.DateOnly, now.In(kst).Format(time.DateOnly), kst)
	if e1 != nil || e2 != nil || since.After(until) || until.After(today) {
		return errors.New("--since와 --until을 한국 시간 기준 YYYY-MM-DD로 지정하세요. 미래 날짜나 역순은 지원하지 않습니다.")
	}
	if o.cmd == "report" {
		if o.dir == "" || !slices.Contains(reportTypes, o.reportType) {
			return errors.New("--dir과 지원하는 --type이 필요합니다.")
		}
		if !until.Before(today) {
			return errors.New("대량 보고서는 어제까지 지정하세요.")
		}
		return nil
	}
	if !entityID.MatchString(o.id) {
		return errors.New("--id에 광고 개체 ID 하나를 지정하세요.")
	}
	seen := map[string]bool{}
	for _, f := range strings.Split(o.fields, ",") {
		if !slices.Contains(metrics, f) || seen[f] {
			return errors.New("--fields에 지원하지 않는 지표나 중복이 있습니다.")
		}
		seen[f] = true
	}
	if o.breakdown == "" {
		if o.campaignType != "" {
			return errors.New("--campaign-type은 --breakdown과 함께 사용하세요.")
		}
		return nil
	}
	if o.daily || !slices.Contains([]string{"pcMblTp", "dayw", "hh24", "regnNo"}, o.breakdown) {
		return errors.New("분류는 기간 요약에 한 가지씩만 지원합니다.")
	}
	var window, history int
	switch o.campaignType {
	case "powerlink", "shopping", "content", "new":
		window, history = 7, 7
	case "brand", "place":
		window, history = 90, 120
	default:
		return errors.New("분류 조회에는 --campaign-type이 필요합니다.")
	}
	if until.Sub(since) >= time.Duration(window)*24*time.Hour || (o.live && since.Before(today.AddDate(0, 0, -history))) {
		return errors.New("해당 캠페인의 분류 조회 가능 기간을 벗어났습니다.")
	}
	return nil
}

func (r *result) campaigns(c *client) {
	r.columns = []string{"nccCampaignId", "name", "campaignTp", "status", "error"}
	var data []row
	if e := c.read("GET", "/ncc/campaigns", nil, nil, &data); e != nil {
		r.Rows = append(r.Rows, row{"error": e.Error()})
		return
	}
	if data == nil {
		r.Rows = append(r.Rows, row{"error": "invalid_response"})
		return
	}
	for _, campaign := range data {
		v := row{}
		for _, field := range r.columns[:4] {
			v[field] = campaign[field]
		}
		if v["nccCampaignId"] == nil {
			v["error"] = "invalid_response"
		}
		r.Rows = append(r.Rows, v)
	}
}

type statSet struct {
	Data    []row `json:"data"`
	Summary struct {
		Start string `json:"dateStart"`
		End   string `json:"dateEnd"`
	} `json:"summary"`
	Cycle string `json:"cycleBaseTm"`
}

func (r *result) stats(c *client, o options) {
	fields := strings.Split(o.fields, ",")
	r.columns = []string{"id", "since", "until", "rowType", "dateStart", "dateEnd", "cycleBaseTm", "breakdown", "name"}
	r.columns = append(r.columns, fields...)
	r.columns = append(r.columns, "error")
	increment, kind := "allDays", "summary"
	if o.daily {
		increment, kind = "1", "daily"
	}
	selected, _ := json.Marshal(fields)
	dates, _ := json.Marshal(map[string]string{"since": o.since, "until": o.until})
	q := url.Values{"id": {o.id}, "fields": {string(selected)}, "timeRange": {string(dates)}, "timeIncrement": {increment}}
	if o.breakdown != "" {
		q.Set("breakdown", o.breakdown)
	}
	var response struct {
		statSet
		Daily        *statSet `json:"dailyStatResponse"`
		SummaryStats *statSet `json:"summaryStatResponse"`
	}
	e := c.read("GET", "/stats", q, nil, &response)
	data := &response.statSet
	if o.daily && response.Daily != nil {
		data = response.Daily
	}
	if !o.daily && response.SummaryStats != nil {
		data = response.SummaryStats
	}
	base := func(t string) row {
		v := row{"id": o.id, "since": o.since, "until": o.until, "rowType": t}
		if data.Cycle != "" {
			v["cycleBaseTm"] = data.Cycle
		}
		if data.Summary.Start != "" {
			v["dateStart"] = data.Summary.Start
		}
		if data.Summary.End != "" {
			v["dateEnd"] = data.Summary.End
		}
		return v
	}
	if e != nil || len(data.Data) == 0 {
		v := base(kind)
		v["error"] = "no_data"
		if e != nil {
			v["error"] = e.Error()
		} else if data.Data == nil {
			v["error"] = "invalid_response"
		}
		r.Rows = append(r.Rows, v)
		return
	}
	emit := func(t string, item map[string]any) {
		v := base(t)
		if t == "breakdown" {
			v["breakdown"] = o.breakdown
			v["name"] = item["name"]
		}
		for _, f := range []string{"dateStart", "dateEnd"} {
			if item[f] != nil {
				v[f] = item[f]
			}
		}
		for _, f := range fields {
			v[f] = item[f]
		}
		if item == nil || (item["id"] != nil && item["id"] != o.id) {
			v["error"] = "invalid_response"
		}
		if t == "daily" && item["dateStart"] == nil {
			v["error"] = "missing_date"
			delete(v, "dateStart")
			delete(v, "dateEnd")
		}
		if t == "breakdown" && v["name"] == nil {
			v["error"] = "missing_breakdown"
		}
		r.Rows = append(r.Rows, v)
	}
	for _, item := range data.Data {
		emit(kind, item)
		if o.breakdown != "" {
			parts, _ := item["breakdowns"].([]any)
			if len(parts) == 0 {
				emit("breakdown", nil)
			}
			for _, part := range parts {
				m, _ := part.(map[string]any)
				emit("breakdown", m)
			}
		}
	}
}
