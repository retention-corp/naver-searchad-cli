package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const origin = "https://api.searchad.naver.com"

var digits = regexp.MustCompile(`^[0-9]+$`)

type client struct {
	http                  *http.Client
	key, secret, customer string
	wait                  func(time.Duration)
}

func newClient(o options) (*client, error) {
	c := &client{http: &http.Client{Timeout: 120 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, wait: time.Sleep}
	if o.demo {
		c.http.Transport = demoTransport{}
		c.wait = func(time.Duration) {}
		c.customer = "demo"
		return c, nil
	}
	c.key = os.Getenv("NAVER_ADS_API_KEY")
	c.secret = os.Getenv("NAVER_ADS_SECRET_KEY")
	c.customer = os.Getenv("NAVER_ADS_CUSTOMER_ID")
	if c.key == "" || c.secret == "" || !digits.MatchString(c.customer) || strings.HasPrefix(c.key, "op://") || strings.HasPrefix(c.secret, "op://") {
		return nil, errors.New("README.md의 '실제 계정 연결'을 참고해 현재 터미널의 NAVER_ADS_API_KEY(엑세스라이선스), NAVER_ADS_SECRET_KEY(비밀키), NAVER_ADS_CUSTOMER_ID(숫자)를 확인하세요.")
	}
	return c, nil
}

func signature(ts, method, path, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	io.WriteString(mac, ts+"."+method+"."+path)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// Only GET requests may be retried. Never forward credentials across redirects.
func (c *client) request(method, path, query string, body []byte) (io.ReadCloser, error) {
	res, e := c.send(method, path, query, "application/json; charset=UTF-8", body)
	if e != nil {
		return nil, e
	}
	return res.Body, nil
}

func (c *client) send(method, path, query, contentType string, body []byte) (*http.Response, error) {
	target := origin + path
	if query != "" {
		target += "?" + query
	}
	for attempt := 0; ; attempt++ {
		req, e := http.NewRequest(method, target, bytes.NewReader(body))
		if e != nil {
			return nil, errors.New("invalid_request")
		}
		ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
		req.Header.Set("X-API-KEY", c.key)
		req.Header.Set("X-Customer", c.customer)
		req.Header.Set("X-Timestamp", ts)
		req.Header.Set("X-Signature", signature(ts, method, path, c.secret))
		req.Header.Set("Content-Type", contentType)
		res, e := c.http.Do(req)
		if e != nil {
			return nil, errors.New("network_error")
		}
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			return res, nil
		}
		res.Body.Close()
		if res.StatusCode == 429 && attempt < 2 && method == "GET" {
			delay := 1 << attempt
			if v := res.Header.Get("Retry-After"); v != "" {
				seconds, e := strconv.Atoi(v)
				if e != nil || seconds > 60 {
					return nil, errors.New("http_429")
				}
				delay = max(delay, seconds)
			}
			c.wait(time.Duration(delay)*time.Second + time.Duration(rand.IntN(500))*time.Millisecond)
			continue
		}
		return nil, errors.New("http_" + strconv.Itoa(res.StatusCode))
	}
}

func (c *client) read(method, path string, q url.Values, body any, dst any) error {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	stream, e := c.request(method, path, q.Encode(), data)
	if e != nil {
		return e
	}
	defer stream.Close()
	dec := json.NewDecoder(stream)
	dec.UseNumber()
	if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("invalid_response")
	}
	return nil
}

func (c *client) download(raw string, w io.Writer) error {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Host != "api.searchad.naver.com" || u.User != nil || u.EscapedPath() != "/report-download" || u.RawQuery == "" || u.Fragment != "" {
		return errors.New("invalid_download_url")
	}
	body, e := c.request("GET", "/report-download", u.RawQuery, nil)
	if e != nil {
		return e
	}
	defer body.Close()
	if n, e := io.Copy(w, body); e != nil || n == 0 {
		return errors.New("download_failed")
	}
	return nil
}
