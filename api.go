package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed catalog.json
var catalogJSON []byte

type catalog struct {
	Operations  map[string]operation                  `json:"operations"`
	Definitions map[string]map[string]json.RawMessage `json:"definitions"`
}
type operation struct {
	Source   string          `json:"source"`
	Method   string          `json:"method"`
	Path     string          `json:"path"`
	Template string          `json:"template"`
	Effect   string          `json:"effect"`
	Params   []param         `json:"params"`
	Body     json.RawMessage `json:"body,omitempty"`
}
type param struct {
	Name     string   `json:"name"`
	In       string   `json:"in"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Default  string   `json:"default,omitempty"`
	Enum     []string `json:"enum,omitempty"`
}

func outputJSON(w io.Writer, data any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if enc.Encode(data) != nil {
		return errors.New("결과를 기록하지 못했습니다.")
	}
	return nil
}

var groupNames = map[string]string{
	"ad-accounts": "광고 계정", "manager-accounts": "관리자 계정", "ad-extensions": "확장 소재",
	"adgroups": "광고그룹", "ads": "광고 소재", "analytics": "전환 분석", "bill-recipient-histories": "세금계산서 발행처 위임 이력",
	"bizmoney": "비즈머니 잔액과 내역", "brand-contracts": "브랜드검색 계약", "campaigns": "캠페인",
	"channels": "비즈채널", "criterion": "타기팅 조건과 입찰 가중치", "criterion-dictionary": "타기팅 코드",
	"documents": "서류와 파일", "estimate": "예상 입찰가와 성과", "inspect-history": "검수 이력",
	"ip-exclusions": "노출 제한 IP", "keywords": "등록 키워드", "keywordstool": "연관 키워드와 검색량",
	"label-refs": "라벨 연결", "labels": "라벨", "managed-keywords": "관리 키워드", "master-reports": "마스터 보고서",
	"npc-estimate": "콘텐츠 광고 예측", "npla-estimate": "쇼핑 광고 예측", "product-groups": "상품 그룹",
	"purchasable-place-channels": "구매 가능 플레이스 채널", "restricted-keywords": "제외 검색어",
	"shared-budgets": "공유 예산", "stat-reports": "대량 성과 보고서", "stats": "성과 통계",
	"targets": "타기팅", "time-contracts": "시간 단위 계약",
}

func listGroups(cat catalog, w io.Writer) error {
	groups := map[string]int{}
	for name := range cat.Operations {
		group, _, _ := strings.Cut(name, " ")
		groups[group]++
	}
	var names []string
	for group := range groups {
		names = append(names, group)
	}
	slices.Sort(names)
	fmt.Fprintf(w, "%d개 그룹 · %d개 작업 · api list 그룹명 으로 명령 확인\n", len(groups), len(cat.Operations))
	for _, group := range names {
		fmt.Fprintf(w, "%-30s %2d  %s\n", group, groups[group], groupNames[group])
	}
	return nil
}

func listAPI(cat catalog, args []string, w io.Writer) error {
	group := ""
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		} else if group == "" {
			group = a
		} else {
			return errors.New("api list [그룹] [--json] 형식으로 사용하세요.")
		}
	}
	var names []string
	entries := map[string]operation{}
	for name, op := range cat.Operations {
		if group == "" || strings.HasPrefix(name, group+" ") {
			names = append(names, name)
			entries[name] = op
		}
	}
	if len(names) == 0 {
		return errors.New("그룹 이름을 확인하세요. api list로 전체 명령을 볼 수 있습니다.")
	}
	if asJSON {
		return outputJSON(w, row{"schemaVersion": 1, "count": len(names), "operations": entries})
	}
	slices.Sort(names)
	fmt.Fprintf(w, "공개 작업 %d개 · api 그룹 명령 --help 로 옵션 확인 · 기본값은 미리보기\n", len(names))
	for _, name := range names {
		op := entries[name]
		fmt.Fprintf(w, "api %-41s %s  %-6s %s\n", name, effectLabel(op), op.Method, op.Template)
	}
	return nil
}
func effectLabel(op operation) string {
	return map[string]string{"read": "조회", "write": "변경", "delete": "삭제"}[op.Effect]
}

func describe(cat catalog, name string, op operation, w io.Writer) error {
	defs := map[string]json.RawMessage{}
	// Include only definitions reachable from this operation's body.
	var visit func(json.RawMessage)
	visit = func(raw json.RawMessage) {
		for key, def := range cat.Definitions[op.Source] {
			if defs[key] == nil && bytes.Contains(raw, []byte(`"#/definitions/`+key+`"`)) {
				defs[key] = def
				visit(def)
			}
		}
	}
	visit(op.Body)
	return outputJSON(w, row{"command": "api " + name, "operation": op, "definitions": defs})
}

type apiRequest struct {
	path                          string
	query                         url.Values
	body                          []byte
	contentType, upload, download string
	live, apply, confirm          bool
}

func supportsDownload(name string) bool {
	return name == "stat-reports get" || name == "master-reports get"
}

func prepare(name string, op operation, args []string, in io.Reader, w io.Writer) (apiRequest, error) {
	req := apiRequest{path: op.Path, query: url.Values{}, contentType: "application/json; charset=UTF-8"}
	fs := flag.NewFlagSet("api "+name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dry := fs.Bool("dry-run", false, "전송 없이 요청 확인 (기본값)")
	fs.BoolVar(&req.live, "live", false, "실제 요청 전송")
	if op.Effect != "read" {
		fs.BoolVar(&req.apply, "apply", false, "실제 변경 허용")
	}
	if op.Effect == "delete" {
		fs.BoolVar(&req.confirm, "confirm-delete", false, "삭제 대상 확인")
	}
	if supportsDownload(name) {
		fs.StringVar(&req.download, "download", "", "완료된 보고서를 저장할 새 파일")
	}
	var body string
	if op.Body != nil {
		fs.StringVar(&body, "body", "", "필수 JSON 본문, @파일 또는 표준 입력(-)")
	}
	for _, p := range op.Params {
		desc := map[string]string{"path": "경로", "query": "쿼리", "formData": "첨부 파일"}[p.In]
		if p.Required {
			desc += " 필수"
		}
		if p.Type == "array" {
			desc += " 복수 값은 옵션 반복"
		}
		if len(p.Enum) > 0 {
			desc += " · " + strings.Join(p.Enum, ", ")
		}
		if p.Default != "" {
			desc += " · 기본값 " + p.Default
		}
		fs.Func(p.Name, desc, func(value string) error {
			if strings.TrimSpace(value) == "" {
				return errors.New("빈 값")
			}
			if p.In == "path" {
				slot := "{" + p.Name + "}"
				if !strings.Contains(req.path, slot) || !entityID.MatchString(value) {
					return errors.New("경로 값 오류")
				}
				req.path = strings.ReplaceAll(req.path, slot, value)
			} else if p.In == "formData" {
				req.upload = value
			} else {
				if req.query.Has(p.Name) && p.Type != "array" {
					return errors.New("중복 옵션")
				}
				req.query.Add(p.Name, value)
			}
			return nil
		})
	}
	if e := fs.Parse(args); e != nil {
		if e == flag.ErrHelp {
			fmt.Fprintf(w, "api %s · %s · %s %s\n기본값은 미리보기입니다. --schema 로 입력 구조를 확인하세요.\n", name, effectLabel(op), op.Method, op.Template)
			fs.SetOutput(w)
			fs.PrintDefaults()
			return req, e
		}
		return req, errors.New("옵션 이름, 값 또는 중복을 확인하세요. --help로 옵션을 볼 수 있습니다.")
	}
	if fs.NArg() != 0 {
		return req, errors.New("모든 인수는 이름이 있는 옵션으로 지정하세요.")
	}
	if req.live && *dry {
		return req, errors.New("--dry-run과 --live를 함께 쓸 수 없습니다.")
	}
	if req.live && op.Effect != "read" && !req.apply {
		return req, errors.New("변경 요청에는 --live --apply가 필요합니다.")
	}
	if req.live && op.Effect == "delete" && !req.confirm {
		return req, errors.New("삭제 요청에는 --confirm-delete도 필요합니다.")
	}
	if !req.live && (req.apply || req.confirm) {
		return req, errors.New("미리보기에서는 --apply와 --confirm-delete를 빼세요.")
	}
	for _, p := range op.Params {
		if p.Default != "" && !req.query.Has(p.Name) {
			req.query.Set(p.Name, p.Default)
		}
		missing := p.In == "query" && !req.query.Has(p.Name) || p.In == "path" && strings.Contains(req.path, "{"+p.Name+"}") || p.In == "formData" && req.upload == ""
		if missing && p.Required {
			return req, fmt.Errorf("--%s 값이 필요합니다.", p.Name)
		}
	}
	if strings.ContainsAny(req.path, "{}?") {
		return req, errors.New("경로 변수가 남아 있습니다.")
	}
	if op.Body != nil {
		var e error
		switch {
		case body == "-":
			req.body, e = io.ReadAll(in)
		case strings.HasPrefix(body, "@"):
			req.body, e = os.ReadFile(body[1:])
		default:
			req.body = []byte(body)
		}
		req.body = bytes.TrimSpace(bytes.TrimPrefix(req.body, []byte("\xef\xbb\xbf")))
		if e != nil || !json.Valid(req.body) {
			return req, errors.New("--body에 유효한 JSON 또는 @파일이 필요합니다.")
		}
		var schema struct{ Type string }
		json.Unmarshal(op.Body, &schema)
		if schema.Type == "array" && req.body[0] != '[' || schema.Type != "array" && req.body[0] != '{' {
			return req, errors.New("본문의 배열 또는 객체 형식을 --schema와 대조하세요.")
		}
	}
	if req.upload != "" {
		info, e := os.Stat(req.upload)
		if e != nil || !info.Mode().IsRegular() || strings.ContainsAny(filepath.Base(req.upload), "\r\n") {
			return req, errors.New("첨부 파일을 확인하세요.")
		}
	}
	if req.download != "" {
		if _, e := os.Lstat(req.download); !os.IsNotExist(e) {
			return req, errors.New("다운로드에는 새 파일 경로를 지정하세요.")
		}
	}
	return req, nil
}

func (req apiRequest) preview(name string, op operation, w io.Writer) error {
	data := row{"schemaVersion": 1, "mode": "preview", "command": "api " + name, "method": op.Method, "path": req.path, "query": req.query, "effect": op.Effect}
	if req.body != nil {
		data["body"] = json.RawMessage(req.body)
	}
	if req.upload != "" {
		data["file"] = filepath.Base(req.upload)
	}
	if req.download != "" {
		data["download"] = req.download
	}
	return outputJSON(w, data)
}

type remoteError struct{ error }

func (req apiRequest) execute(c *client, name string, op operation, w io.Writer) error {
	if req.upload != "" {
		f, e := os.Open(req.upload)
		if e != nil {
			return errors.New("첨부 파일을 열 수 없습니다.")
		}
		defer f.Close()
		var buf bytes.Buffer
		form := multipart.NewWriter(&buf)
		part, e := form.CreateFormFile("file", filepath.Base(req.upload))
		if e != nil {
			return errors.New("파일 이름을 확인하세요.")
		}
		if _, e = io.Copy(part, f); e != nil || form.Close() != nil {
			return errors.New("첨부 파일을 읽지 못했습니다.")
		}
		req.body = buf.Bytes()
		req.contentType = form.FormDataContentType()
	}
	res, e := c.send(op.Method, req.path, req.query.Encode(), req.contentType, req.body)
	if e != nil {
		return &remoteError{e}
	}
	defer res.Body.Close()
	result := row{"schemaVersion": 1, "mode": "live", "command": "api " + name, "httpStatus": res.StatusCode}
	raw, e := io.ReadAll(res.Body)
	if e != nil {
		return &remoteError{errors.New("응답 수신 실패. 변경 여부를 조회로 확인하세요.")}
	}
	var data any
	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if dec.Decode(&data) != nil || dec.Decode(new(any)) != io.EOF {
			return &remoteError{errors.New("JSON 응답 해석 실패. 변경 여부를 조회로 확인하세요.")}
		}
	}
	if req.download != "" {
		job, _ := data.(map[string]any)
		if job["status"] != "BUILT" {
			return &remoteError{errors.New("보고서 생성이 완료되지 않았습니다.")}
		}
		rawURL, _ := job["downloadUrl"].(string)
		if e := saveDownload(c, rawURL, req.download); e != nil {
			return &remoteError{e}
		}
		result["file"] = req.download
	}
	removeDownloadURLs(data)
	result["data"] = data
	return outputJSON(w, result)
}

func removeDownloadURLs(data any) {
	switch v := data.(type) {
	case map[string]any:
		delete(v, "downloadUrl")
		for _, item := range v {
			removeDownloadURLs(item)
		}
	case []any:
		for _, item := range v {
			removeDownloadURLs(item)
		}
	}
}

func runAPI(args []string, in io.Reader, out io.Writer, connect func(options) (*client, error)) error {
	var cat catalog
	if json.Unmarshal(catalogJSON, &cat) != nil {
		return errors.New("API 목록을 읽지 못했습니다.")
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "groups" {
		return listGroups(cat, out)
	}
	if args[0] == "list" {
		return listAPI(cat, args[1:], out)
	}
	if len(args) == 1 || args[1] == "--help" {
		return listAPI(cat, args[:1], out)
	}
	name := args[0] + " " + args[1]
	op, ok := cat.Operations[name]
	if !ok {
		return errors.New("지원하지 않는 작업입니다. api list로 이름을 확인하세요.")
	}
	if len(args) == 3 && args[2] == "--schema" {
		return describe(cat, name, op, out)
	}
	req, e := prepare(name, op, args[2:], in, out)
	if e == flag.ErrHelp {
		return nil
	}
	if e != nil {
		return e
	}
	if !req.live {
		return req.preview(name, op, out)
	}
	c, e := connect(options{live: true})
	if e != nil {
		return e
	}
	return req.execute(c, name, op, out)
}
