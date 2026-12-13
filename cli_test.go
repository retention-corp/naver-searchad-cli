package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fake(f transport) *client {
	c, _ := newClient(options{demo: true})
	c.http.Transport = f
	c.secret = "test-secret"
	c.key = "private-api-key"
	c.customer = "12345678"
	return c
}

func execute(t *testing.T, code int, in string, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	got := run(args, strings.NewReader(in), &out, &stderr)
	if got != code {
		t.Fatalf("%q: got %d, want %d: %s %s", args, got, code, stderr.String(), out.String())
	}
	for _, s := range []string{"test-secret", "private-api-key", "12345678", "download-token"} {
		if strings.Contains(out.String()+stderr.String(), s) {
			t.Fatal("secret leaked")
		}
	}
	return out.String()
}

func TestModeAndFileSafety(t *testing.T) {
	for _, key := range []string{"NAVER_ADS_SECRET_KEY", "NAVER_ADS_API_KEY", "NAVER_ADS_CUSTOMER_ID"} {
		t.Setenv(key, "")
	}
	execute(t, 2, "", "campaigns", "--live")
	execute(t, 2, "", "campaigns", "--demo", "--live")
	execute(t, 2, "", "campaigns")
	execute(t, 2, "", "campaigns", "--secret=test-secret")
	execute(t, 0, "", "campaigns", "--demo")
	dest := filepath.Join(t.TempDir(), "기존.csv")
	execute(t, 0, "", "keywords", "related", "--demo", "--out", dest, "원두")
	execute(t, 2, "", "campaigns", "--demo", "--out", dest)
	b, e := os.ReadFile(dest)
	if e != nil || !strings.Contains(string(b), "원두추천") {
		t.Fatal("file overwritten")
	}
}

func TestBounds(t *testing.T) {
	for _, tc := range []struct{ pc, mobile, lo, hi any }{
		{37, "<10", int64(37), int64(46)}, {"< 10", " <10 ", int64(0), int64(18)},
		{0, 0, int64(0), int64(0)}, {"1,234", "0", int64(1234), int64(1234)},
		{120, nil, nil, nil}, {0, "N/A", nil, nil}, {1, "<100", nil, nil}, {-1, 0, nil, nil},
	} {
		v := row{}
		keyword{PC: tc.pc, Mobile: tc.mobile}.fill(v)
		if v["totalMin"] != tc.lo || v["totalMax"] != tc.hi || v["monthlyMobileQcCnt"] != tc.mobile || (tc.lo == nil) != (v["error"] != nil) {
			t.Errorf("%v -> %v", tc, v)
		}
	}
}

func TestCompareFormats(t *testing.T) {
	in := "\ufeff커피\r\n원두\r\n콜드브루\r\n미반환\r\n누락\r\n커 피\r\n"
	args := []string{"keywords", "compare", "--demo", "--input", "-"}
	raw := execute(t, 3, in, args...)
	var r result
	if json.Unmarshal([]byte(raw), &r) != nil || r.Status != "partial" || len(r.Rows) != 6 || r.Rows[3]["error"] != "not_returned" || r.Rows[5]["error"] != "invalid_keyword" {
		t.Fatal(raw)
	}
	encoded := execute(t, 3, in, append(args, "--format", "csv")...)
	if !strings.HasPrefix(encoded, "\ufeff") {
		t.Fatal("missing BOM")
	}
	records, e := csv.NewReader(strings.NewReader(encoded[3:])).ReadAll()
	if e != nil || len(records) != 7 {
		t.Fatal(e)
	}
	for i, record := range records[1:] {
		for j, key := range records[0] {
			if j < 3 {
				continue
			}
			v := r.Rows[i][key]
			want := ""
			if v != nil {
				want = fmt.Sprint(v)
			}
			if record[j] != want {
				t.Fatal(key, record[j], want)
			}
		}
	}
	clean := execute(t, 0, "", append(args, "--strip-spaces", "커 피")...)
	if !strings.Contains(clean, `"input": "커 피"`) || !strings.Contains(clean, `"query": "커피"`) {
		t.Fatal(clean)
	}
	execute(t, 1, "", "keywords", "compare", "--demo", "커 피", "a,b", "")
	formula := execute(t, 0, "", "keywords", "compare", "--demo", "--format", "csv", "=1+1")
	if !strings.Contains(formula, "'=1+1") {
		t.Fatal(formula)
	}
}

func TestSignatureRetryAndBatchFailure(t *testing.T) {
	if signature("1700000000000", "GET", "/keywordstool", "test-secret") != "pLnZJtUUxfdXitHXWo/EvKzookF5hlb/Rs2Fuw1W4js=" {
		t.Fatal("signature")
	}
	calls := 0
	c := fake(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.URL.Host != "api.searchad.naver.com" || req.URL.Path != "/keywordstool" || req.Header.Get("X-Signature") != signature(req.Header.Get("X-Timestamp"), "GET", "/keywordstool", "test-secret") || req.Header.Get("X-API-KEY") != "private-api-key" || req.Header.Get("X-Customer") != "12345678" {
			t.Fatal("request contract")
		}
		hint := req.URL.Query().Get("hintKeywords")
		if hint == "a,b,c,d,e" {
			return response(429, "private-api-key"), nil
		}
		if hint != "f" {
			t.Fatal(hint)
		}
		return response(200, `{"keywordList":[{"relKeyword":"F","monthlyPcQcCnt":0,"monthlyMobileQcCnt":"< 10"}]}`), nil
	})
	r := result{}
	r.keywords(c, options{words: []string{"a", "b", "c", "d", "e", "f", "F"}})
	if calls != 4 || len(r.Rows) != 7 || r.Rows[0]["error"] != "http_429" || r.Rows[5]["totalMax"] != int64(9) || r.Rows[6]["input"] != "F" {
		t.Fatal(calls, r.Rows)
	}
}

func TestFailureRedaction(t *testing.T) {
	for _, status := range []int{400, 401, 403, 302, 500} {
		calls := 0
		c := fake(func(*http.Request) (*http.Response, error) {
			calls++
			res := response(status, "private-api-key")
			res.Header.Set("Location", "https://example.invalid/?test-secret")
			return res, nil
		})
		r := result{}
		r.campaigns(c)
		if calls != 1 || r.Rows[0]["error"] != fmt.Sprintf("http_%d", status) {
			t.Fatal(r.Rows)
		}
	}
}

func TestStats(t *testing.T) {
	args := []string{"stats", "--demo", "--id", "demo-1", "--since", "2025-01-01", "--until", "2025-01-02"}
	daily := execute(t, 0, "", append(args, "--daily")...)
	if strings.Count(daily, `"rowType": "daily"`) != 2 {
		t.Fatal(daily)
	}
	execute(t, 2, "", append(args, "--daily", "--breakdown", "pcMblTp", "--campaign-type", "brand")...)
	execute(t, 2, "", append(args, "--fields", "bad")...)
	execute(t, 2, "", append(args, "--until", "2024-01-02")...)
	c := fake(func(req *http.Request) (*http.Response, error) {
		q := req.URL.Query()
		if q.Get("timeIncrement") != "allDays" || q.Get("id") != "abc" || q.Get("breakdown") != "pcMblTp" || q.Get("fields") != `["clkCnt","convAmt"]` || q.Get("timeRange") != `{"since":"2025-01-01","until":"2025-01-02"}` {
			t.Fatal(q)
		}
		return response(200, `{"summaryStatResponse":{"data":[{"id":"abc","clkCnt":0,"breakdowns":[{"name":"PC","clkCnt":0}]}],"cycleBaseTm":"202501020000"}}`), nil
	})
	r := result{}
	r.stats(c, options{id: "abc", fields: "clkCnt,convAmt", breakdown: "pcMblTp", since: "2025-01-01", until: "2025-01-02"})
	if len(r.Rows) != 2 || r.Rows[0]["convAmt"] != nil || r.Rows[0]["dateStart"] != nil || r.Rows[1]["name"] != "PC" || r.Rows[1]["clkCnt"] != json.Number("0") {
		t.Fatal(r.Rows)
	}
}

func TestBreakdownWindowKST(t *testing.T) {
	now := time.Date(2025, 1, 8, 15, 0, 0, 0, time.UTC)
	o := options{cmd: "stats", id: "abc", live: true, fields: "impCnt", campaignType: "powerlink", breakdown: "pcMblTp", since: "2025-01-02", until: "2025-01-08"}
	if o.validateDates(now) != nil {
		t.Fatal("valid 7 days")
	}
	o.until = "2025-01-09"
	if o.validateDates(now) == nil {
		t.Fatal("8 days")
	}
	o.until = "2025-01-01"
	o.since = o.until
	if o.validateDates(now) == nil {
		t.Fatal("outside history")
	}
	o.campaignType = "brand"
	if o.validateDates(now) != nil {
		t.Fatal("valid brand range")
	}
}

func TestReportResumeAndPrivacy(t *testing.T) {
	posts, gets := 0, 0
	c := fake(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/stat-reports":
			b, _ := io.ReadAll(req.Body)
			posts++
			if req.Method != "POST" || string(b) != fmt.Sprintf(`{"reportTp":"AD_DETAIL","statDt":"2025010%d"}`, posts) {
				t.Fatal(string(b))
			}
			return response(200, fmt.Sprintf(`{"reportJobId":%d,"status":"REGIST"}`, posts)), nil
		case "/stat-reports/2":
			gets++
			if gets == 1 {
				return response(403, "private-api-key"), nil
			}
			return response(200, `{"reportJobId":2,"status":"NONE"}`), nil
		case "/stat-reports/1":
			return response(200, `{"reportJobId":1,"statDt":"2024-12-31T15:00:00Z","status":"BUILT","downloadUrl":"https://api.searchad.naver.com/report-download?authtoken=download-token"}`), nil
		case "/report-download":
			if req.URL.Query().Get("authtoken") != "download-token" {
				t.Fatal("download query")
			}
			return response(200, "원두\t0\n"), nil
		}
		t.Fatal("unexpected request")
		return nil, nil
	})
	o := options{dir: t.TempDir(), reportType: "AD_DETAIL", since: "2025-01-01", until: "2025-01-02"}
	check := result{Mode: "live"}
	check.reports(c, o)
	if posts != 0 || check.Rows[0]["error"] != "create_flag_required" {
		t.Fatal(check)
	}
	o.create = true
	r := result{Mode: "live"}
	r.reports(c, o)
	var buf bytes.Buffer
	r.write(&buf, "json")
	if r.Status != "partial" || r.Rows[1]["reportJobId"] != "2" || strings.Contains(buf.String(), "download-token") {
		t.Fatal(buf.String())
	}
	saved, e := os.ReadFile(r.Rows[0]["file"].(string))
	if e != nil || string(saved) != "원두\t0\n" {
		t.Fatal(e)
	}
	o.create = false
	retry := result{Mode: "live"}
	retry.reports(c, o)
	if posts != 2 || retry.Rows[0]["status"] != "LOCAL" || retry.Rows[1]["status"] != "NONE" {
		t.Fatal(retry)
	}
}

func TestUncertainCreationAndDownloadGuard(t *testing.T) {
	calls := 0
	c := fake(func(req *http.Request) (*http.Response, error) { calls++; return nil, errors.New("download-token") })
	o := options{dir: t.TempDir(), reportType: "AD", since: "2025-01-01", until: "2025-01-01", create: true}
	r := result{}
	r.reports(c, o)
	r.reports(c, o)
	if !reflect.DeepEqual([]any{r.Rows[0]["error"], r.Rows[1]["error"]}, []any{"network_error", "creation_unconfirmed"}) {
		t.Fatal(r.Rows)
	}
	for _, raw := range []string{"http://api.searchad.naver.com/report-download?a=b", origin + "/other?a=b", "https://example.invalid/report-download?a=b"} {
		if c.download(raw, io.Discard) == nil {
			t.Fatal("unsafe URL")
		}
	}
	if calls != 1 {
		t.Fatal("unexpected request")
	}
}
