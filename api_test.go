package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllPublicOperations(t *testing.T) {
	var cat catalog
	if e := json.Unmarshal(catalogJSON, &cat); e != nil {
		t.Fatal(e)
	}
	if len(cat.Operations) != 125 {
		t.Fatal(len(cat.Operations))
	}
	dir := t.TempDir()
	upload := filepath.Join(dir, "서류.txt")
	if e := os.WriteFile(upload, []byte("synthetic"), 0600); e != nil {
		t.Fatal(e)
	}
	counts := map[string]int{}
	for name, op := range cat.Operations {
		counts[op.Effect]++
		t.Run(name, func(t *testing.T) {
			args := strings.Fields(name)
			expectedPath := op.Path
			for _, p := range op.Params {
				value := "123"
				if len(p.Enum) > 0 {
					value = p.Enum[0]
				}
				if p.In == "formData" {
					value = upload
				}
				if p.In == "path" {
					expectedPath = strings.ReplaceAll(expectedPath, "{"+p.Name+"}", value)
				}
				args = append(args, "--"+p.Name, value)
			}
			if op.Body != nil {
				var schema struct{ Type string }
				json.Unmarshal(op.Body, &schema)
				body := `{"sample":true}`
				if schema.Type == "array" {
					body = `["sample"]`
				}
				args = append(args, "--body", body)
			}
			contacted := 0
			connect := func(o options) (*client, error) {
				contacted++
				return fake(func(req *http.Request) (*http.Response, error) {
					if req.URL.Host != "api.searchad.naver.com" || req.URL.Scheme != "https" || req.URL.Path != expectedPath || req.Method != op.Method {
						t.Fatalf("route %s %s", req.Method, req.URL)
					}
					if req.Header.Get("X-Signature") != signature(req.Header.Get("X-Timestamp"), op.Method, expectedPath, "test-secret") {
						t.Fatal("signature")
					}
					for _, p := range op.Params {
						if p.In == "query" && req.URL.Query().Get(p.Name) == "" {
							t.Fatal("missing " + p.Name)
						}
					}
					if op.Body != nil {
						b, e := io.ReadAll(req.Body)
						if e != nil || !json.Valid(b) {
							t.Fatal("missing json")
						}
					}
					if name == "documents upload" {
						f, header, e := req.FormFile("file")
						if e != nil {
							t.Fatal(e)
						}
						defer f.Close()
						b, _ := io.ReadAll(f)
						if string(b) != "synthetic" || header.Filename != "서류.txt" {
							t.Fatal("multipart")
						}
					}
					if op.Method == "DELETE" {
						return response(204, ""), nil
					}
					return response(200, `{"id":123456789012345678,"downloadUrl":"download-token"}`), nil
				}), nil
			}
			var out bytes.Buffer
			runCommand := func() error { out.Reset(); return runAPI(args, nil, &out, connect) }
			if e := runCommand(); e != nil || contacted != 0 || !strings.Contains(out.String(), `"mode": "preview"`) {
				t.Fatal("preview", e)
			}
			args = append(args, "--live")
			if op.Effect != "read" {
				if runCommand() == nil || contacted != 0 {
					t.Fatal("unguarded write")
				}
				args = append(args, "--apply")
			}
			if op.Method == "DELETE" {
				if runCommand() == nil || contacted != 0 {
					t.Fatal("unguarded delete")
				}
				args = append(args, "--confirm-delete")
			}
			if e := runCommand(); e != nil || contacted != 1 || !json.Valid(out.Bytes()) || strings.Contains(out.String(), "download-token") {
				t.Fatal(e, out.String())
			}
			if op.Method != "DELETE" && !strings.Contains(out.String(), "123456789012345678") {
				t.Fatal("precision")
			}
		})
	}
	if counts["read"] != 72 || counts["write"] != 36 || counts["delete"] != 17 {
		t.Fatal(counts)
	}
}

func TestAPIDiscoveryAndGuards(t *testing.T) {
	raw := execute(t, 0, "", "api", "list", "--json")
	if !strings.Contains(raw, `"count": 125`) || strings.Contains(raw, "/tool/client-ip") {
		t.Fatal("catalog")
	}
	if !strings.Contains(execute(t, 0, "", "api", "campaigns", "update", "--schema"), "CampaignRequest") {
		t.Fatal("schema")
	}
	if !strings.Contains(execute(t, 0, "", "api", "campaigns", "update", "--help"), "campaignId") {
		t.Fatal("help")
	}
	execute(t, 2, "", "api", "campaigns", "delete", "--campaignId", "../campaigns")
	execute(t, 2, "", "api", "campaigns", "delete-many", "--live", "--apply", "--confirm-delete")
	execute(t, 2, "", "api", "campaigns", "update", "--campaignId", "abc", "--body", "[]")
	execute(t, 2, "", "api", "keywords", "create", "--nccAdgroupId", "grp-demo", "--body", "{}")
	execute(t, 2, "", "api", "campaigns", "create", "--body", "not-json")
	execute(t, 2, "", "api", "stats", "get", "--typo", "x")
	execute(t, 2, "", "api", "invented", "delete-all")
	raw = execute(t, 0, "", "api", "campaigns", "delete-many", "--ids", "a", "--ids", "b")
	if !strings.Contains(raw, `"a"`) || !strings.Contains(raw, `"b"`) {
		t.Fatal(raw)
	}
	s := execute(t, 0, `{"userLock":true}`, "api", "campaigns", "update", "--campaignId", "cmp-demo", "--fields", "userLock", "--body", "-")
	if !strings.Contains(s, "/ncc/campaigns/cmp-demo") || !strings.Contains(s, `"userLock": true`) {
		t.Fatal(s)
	}
}

func TestMasterDownload(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "보고서.tsv")
	c := fake(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/master-reports/demo":
			return response(200, fmt.Sprintf(`{"status":"BUILT","downloadUrl":"%s/report-download?token=download-token"}`, origin)), nil
		case "/report-download":
			return response(200, "test\t123\n"), nil
		default:
			t.Fatal(req.URL.Path)
			return nil, nil
		}
	})
	var out bytes.Buffer
	e := runAPI([]string{"master-reports", "get", "--id", "demo", "--live", "--download", dest}, nil, &out, func(options) (*client, error) { return c, nil })
	if e != nil || strings.Contains(out.String(), "download-token") {
		t.Fatal(e)
	}
	b, e := os.ReadFile(dest)
	if e != nil || string(b) != "test\t123\n" {
		t.Fatal(e)
	}
}
