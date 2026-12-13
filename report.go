package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type reportJob struct {
	ID     json.Number `json:"reportJobId"`
	Status string      `json:"status"`
	URL    string      `json:"downloadUrl"`
	Type   string      `json:"reportTp"`
	Date   string      `json:"statDt"`
}

func (r *result) reports(c *client, o options) {
	r.columns = []string{"reportTp", "requestedDate", "statDt", "reportJobId", "status", "file", "error"}
	start, _ := time.Parse(time.DateOnly, o.since)
	end, _ := time.Parse(time.DateOnly, o.until)
	// Separate accounts and demo runs without recording a customer ID or a download URL.
	prefix := fmt.Sprintf("%s-%x-%s", r.Mode, sha256.Sum256([]byte(c.customer)), o.reportType)
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		date := d.Format("20060102")
		v := row{"requestedDate": d.Format(time.DateOnly), "reportTp": o.reportType}
		base := filepath.Join(o.dir, prefix+"-"+date)
		if e := processDate(c, o, base, date, v); e != nil {
			v["error"] = e.Error()
		}
		r.Rows = append(r.Rows, v)
	}
}

// Reserve a date before POST. An empty checkpoint means creation may have succeeded.
func loadOrCreate(c *client, o options, base, date string) (reportJob, error) {
	var job reportJob
	data, e := os.ReadFile(base + ".job")
	if e == nil {
		if !digits.Match(data) {
			return job, errors.New("creation_unconfirmed")
		}
		job.ID = json.Number(data)
		return job, nil
	}
	if !os.IsNotExist(e) {
		return job, errors.New("checkpoint_unreadable")
	}
	if !o.demo && !o.create {
		return job, errors.New("create_flag_required")
	}
	if os.MkdirAll(o.dir, 0700) != nil {
		return job, errors.New("directory_error")
	}
	f, e := os.OpenFile(base+".job", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return job, errors.New("checkpoint_locked")
	}
	defer f.Close()
	e = c.read("POST", "/stat-reports", nil, row{"reportTp": o.reportType, "statDt": date}, &job)
	if e != nil {
		return job, e
	}
	if !digits.MatchString(job.ID.String()) {
		return reportJob{}, errors.New("creation_unconfirmed")
	}
	if _, e = f.WriteString(job.ID.String()); e != nil || f.Sync() != nil {
		return job, errors.New("checkpoint_write_failed")
	}
	return job, nil
}

func processDate(c *client, o options, base, date string, v row) error {
	job, e := loadOrCreate(c, o, base, date)
	id := job.ID.String()
	if id != "" {
		v["reportJobId"] = id
	}
	if e != nil {
		return e
	}
	dest := base + "-" + id + ".tsv"
	if info, e := os.Lstat(dest); e == nil {
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return errors.New("invalid_local_file")
		}
		v["status"] = "LOCAL"
		v["file"] = dest
		return nil
	} else if !os.IsNotExist(e) {
		return errors.New("file_error")
	}
	for poll := 0; ; poll++ {
		if poll > 0 || job.Status == "" {
			job = reportJob{}
			if e = c.read("GET", "/stat-reports/"+id, url.Values{}, nil, &job); e != nil {
				return e
			}
		}
		if job.ID.String() != id || (job.Type != "" && job.Type != o.reportType) {
			return errors.New("job_mismatch")
		}
		if job.Date != "" {
			v["statDt"] = job.Date
			actual := strings.ReplaceAll(job.Date, "-", "")
			if instant, err := time.Parse(time.RFC3339, job.Date); err == nil {
				actual = instant.In(kst).Format("20060102")
			}
			if !strings.HasPrefix(actual, date) {
				return errors.New("date_mismatch")
			}
		}
		switch job.Status {
		case "BUILT":
			v["status"] = job.Status
			if e = saveDownload(c, job.URL, dest); e != nil {
				return e
			}
			v["file"] = dest
			return nil
		case "NONE":
			v["status"] = job.Status
			return nil
		case "REGIST", "WAITING", "RUNNING":
			v["status"] = job.Status
			if poll >= 6 {
				return errors.New("pending")
			}
			c.wait(5 * time.Second)
		case "AGGREGATING", "ERROR":
			v["status"] = job.Status
			return errors.New("report_unavailable")
		default:
			return errors.New("unknown_status")
		}
	}
}

func saveDownload(c *client, raw, dest string) error {
	f, e := os.CreateTemp(filepath.Dir(dest), ".*.part")
	if e != nil {
		return errors.New("file_error")
	}
	defer os.Remove(f.Name())
	e = c.download(raw, f)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil || os.Link(f.Name(), dest) != nil {
		return errors.New("file_error")
	}
	return nil
}
