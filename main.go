package main

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

const version = "0.1.0-dev"
const help = `네이버 검색광고 CLI  ` + version + `

  naver-searchad api groups
  naver-searchad api list campaigns
  naver-searchad api campaigns update --help
  naver-searchad api campaigns update --campaignId demo-1 --fields userLock --body '{"userLock":true}'

api 명령은 기본적으로 요청만 미리 봅니다. 전체 목록은 api list --json 으로 확인하세요.
실제 요청은 --live, 변경은 --live --apply, 삭제는 여기에 --confirm-delete 가 필요합니다.

  naver-searchad keywords compare --demo 커피 원두 콜드브루
  naver-searchad keywords related --demo 커피
  naver-searchad campaigns --demo
  naver-searchad stats --demo --id demo-1 --since 2026-12-01 --until 2026-12-02
  naver-searchad report --demo --type AD_DETAIL --since 2026-12-01 --until 2026-12-02 --dir reports

--demo 는 합성 데이터만 사용합니다. --live 는 권한이 있는 광고 계정에 연결합니다.
--format json|csv 와 --out 새파일 을 지원합니다. 옵션은 키워드 앞에 씁니다.
keywords 에서 --input 파일 또는 --input - 로 한 줄에 한 단어를 읽습니다.
--strip-spaces 를 지정해야 공백을 제거합니다.
stats 는 기간 합계가 기본입니다. --daily 또는 --breakdown pcMblTp 를 선택할 수 있습니다.
report --live 에서 새 서버 작업을 만들려면 --create 를 추가하세요.
날짜는 한국 시간 기준으로 양 끝을 포함합니다. 각 명령 뒤에 --help 로 옵션을 확인하세요.
`

type options struct {
	cmd, format, out, input, id, since, until, fields, breakdown, campaignType, reportType, dir string
	demo, live, strip, daily, create                                                            bool
	words                                                                                       []string
}
type row map[string]any
type result struct {
	Version int    `json:"schemaVersion"`
	Mode    string `json:"mode"`
	Command string `json:"command"`
	Status  string `json:"status"`
	Rows    []row  `json:"rows"`
	columns []string
}

func parse(args []string, w io.Writer) (options, error) {
	var o options
	o.cmd = args[0]
	args = args[1:]
	fs := flag.NewFlagSet("naver-searchad "+o.cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&o.demo, "demo", false, "합성 데이터만 사용")
	fs.BoolVar(&o.live, "live", false, "실제 광고 계정 사용")
	fs.StringVar(&o.format, "format", "json", "json 또는 csv")
	fs.StringVar(&o.out, "out", "", "새 출력 파일 경로")
	switch o.cmd {
	case "keywords":
		if len(args) == 0 || (args[0] != "compare" && args[0] != "related") {
			return o, errors.New("keywords 뒤에 compare 또는 related를 지정하세요.")
		}
		o.cmd += " " + args[0]
		args = args[1:]
		fs.StringVar(&o.input, "input", "", "UTF-8 목록 파일 또는 표준 입력(-)")
		fs.BoolVar(&o.strip, "strip-spaces", false, "입력 원문을 남기고 공백 제거 후 조회")
	case "campaigns":
	case "stats", "report":
		fs.StringVar(&o.since, "since", "", "시작일 YYYY-MM-DD")
		fs.StringVar(&o.until, "until", "", "종료일 YYYY-MM-DD")
		if o.cmd == "stats" {
			fs.StringVar(&o.id, "id", "", "광고 개체 ID 한 개")
			fs.BoolVar(&o.daily, "daily", false, "일별 실적")
			fs.StringVar(&o.fields, "fields", "impCnt,clkCnt,salesAmt,ccnt,convAmt", "쉼표로 구분한 지표")
			fs.StringVar(&o.breakdown, "breakdown", "", "pcMblTp, dayw, hh24, regnNo 중 하나")
			fs.StringVar(&o.campaignType, "campaign-type", "", "분류 조회 시 powerlink, shopping, content, new, brand, place 중 하나")
		} else {
			fs.StringVar(&o.reportType, "type", "AD_DETAIL", "대량 보고서 유형")
			fs.StringVar(&o.dir, "dir", "", "작업 ID와 원본 TSV를 저장할 폴더")
			fs.BoolVar(&o.create, "create", false, "미등록 날짜의 서버 작업 생성 허용")
		}
	default:
		return o, errors.New("지원하지 않는 명령입니다. --help를 확인하세요.")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fs.SetOutput(w)
			fs.Usage()
			return o, err
		}
		return o, errors.New("옵션 또는 값이 잘못되었습니다. 명령 뒤에 --help를 붙여 확인하세요.")
	}
	if o.demo == o.live {
		return o, errors.New("--demo 또는 --live 중 하나만 지정하세요.")
	}
	if o.format != "csv" && o.format != "json" {
		return o, errors.New("--format은 json 또는 csv입니다.")
	}
	o.words = fs.Args()
	if len(o.words) > 0 && !strings.HasPrefix(o.cmd, "keywords ") {
		return o, errors.New("불필요한 인수가 있습니다.")
	}
	for _, word := range o.words {
		if strings.HasPrefix(word, "--") {
			return o, errors.New("옵션을 키워드 앞에 지정하세요.")
		}
	}
	return o, nil
}

func (o *options) readWords(in io.Reader) error {
	if o.input != "" {
		if o.input != "-" {
			f, e := os.Open(o.input)
			if e != nil {
				return errors.New("목록 파일을 열 수 없습니다.")
			}
			defer f.Close()
			in = f
		}
		s := bufio.NewScanner(in)
		first := true
		for s.Scan() {
			v := s.Text()
			if first {
				v = strings.TrimPrefix(v, "\ufeff")
				first = false
			}
			if !utf8.ValidString(v) {
				return errors.New("UTF-8 파일이 필요합니다.")
			}
			o.words = append(o.words, v)
		}
		if s.Err() != nil {
			return errors.New("목록을 읽을 수 없습니다. 줄 길이와 파일을 확인하세요.")
		}
	}
	if len(o.words) == 0 {
		return errors.New("키워드를 한 개 이상 입력하세요.")
	}
	return nil
}

func (r *result) write(w io.Writer, format string) error {
	ok := 0
	for _, v := range r.Rows {
		if v["error"] == nil {
			ok++
		}
	}
	r.Status = "ok"
	if ok < len(r.Rows) {
		r.Status = "partial"
		if ok == 0 {
			r.Status = "failed"
		}
	}
	if format == "json" {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	if _, e := io.WriteString(w, "\ufeff"); e != nil {
		return e
	}
	c := csv.NewWriter(w)
	c.UseCRLF = true
	if e := c.Write(append([]string{"schemaVersion", "mode", "command"}, r.columns...)); e != nil {
		return e
	}
	for _, v := range r.Rows {
		fields := []string{"1", r.Mode, r.Command}
		for _, key := range r.columns {
			val := v[key]
			s := ""
			if val != nil {
				s = fmt.Sprint(val)
			}
			if _, isText := val.(string); isText && strings.ContainsAny(firstChar(strings.TrimSpace(s)), "=+-@") {
				s = "'" + s
			}
			fields = append(fields, s)
		}
		if e := c.Write(fields); e != nil {
			return e
		}
	}
	c.Flush()
	return c.Error()
}
func firstChar(s string) string {
	if s == "" {
		return ""
	}
	return s[:1]
}

func run(args []string, in io.Reader, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" || args[0] == "-h" {
		fmt.Fprint(out, help)
		return 0
	}
	if args[0] == "--version" {
		fmt.Fprintln(out, version)
		return 0
	}
	fail := func(e error) int { fmt.Fprintln(errOut, e); return 2 }
	if args[0] == "api" {
		if e := runAPI(args[1:], in, out, newClient); e != nil {
			var remote *remoteError
			if errors.As(e, &remote) {
				fmt.Fprintln(errOut, e)
				return 1
			}
			return fail(e)
		}
		return 0
	}
	o, e := parse(args, out)
	if e == flag.ErrHelp {
		return 0
	}
	if e != nil {
		return fail(e)
	}
	if strings.HasPrefix(o.cmd, "keywords ") {
		if e = o.readWords(in); e != nil {
			return fail(e)
		}
	}
	if o.cmd == "stats" || o.cmd == "report" {
		if e = o.validateDates(time.Now()); e != nil {
			return fail(e)
		}
	}
	client, e := newClient(o)
	if e != nil {
		return fail(e)
	}
	if o.out != "" {
		f, e := os.OpenFile(o.out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return fail(errors.New("새 출력 파일을 만들 수 없습니다. 경로와 중복 여부를 확인하세요."))
		}
		defer f.Close()
		out = f
	}
	r := result{Version: 1, Mode: "demo", Command: o.cmd, Rows: []row{}}
	if o.live {
		r.Mode = "live"
	}
	switch o.cmd {
	case "keywords compare", "keywords related":
		r.keywords(client, o)
	case "campaigns":
		r.campaigns(client)
	case "stats":
		r.stats(client, o)
	case "report":
		r.reports(client, o)
	}
	if e = r.write(out, o.format); e != nil {
		return fail(errors.New("결과를 기록하지 못했습니다."))
	}
	switch r.Status {
	case "partial":
		return 3
	case "failed":
		return 1
	}
	return 0
}
func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
