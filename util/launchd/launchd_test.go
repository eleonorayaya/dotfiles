package launchd

import (
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func minimalJob() Job {
	return Job{Label: "sh.test.minimal", ProgramArguments: []string{"/bin/true"}}
}

func fullJob() Job {
	return Job{
		Label:            "sh.test.full",
		ProgramArguments: []string{"/usr/bin/tool", "--flag", "value"},
		EnvironmentVariables: map[string]string{
			"ZED":   "last",
			"PATH":  "/usr/bin:/bin",
			"ALPHA": "first",
		},
		RunAtLoad:         true,
		KeepAlive:         true,
		ThrottleInterval:  30,
		ProcessType:       "Interactive",
		StandardOutPath:   "/tmp/out.log",
		StandardErrorPath: "/tmp/err.log",
	}
}

func escapingJob() Job {
	return Job{
		Label:            "a&b<c>\"d'e",
		ProgramArguments: []string{"/x/<y>", "--q=1&2", "caf\u00e9 \u65e5\u672c \U0001F600", "line1\nline2\ttab", "replacement\uFFFDchar"},
		EnvironmentVariables: map[string]string{
			"A&B": "postgres://h/d?a=1&b=2",
			"K":   "it's \"quoted\"",
		},
		StandardOutPath:   "/l/\"og\".log",
		StandardErrorPath: "/l/\"og\".log",
	}
}

func compareGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s mismatch\ngot:\n%s\nwant:\n%s", name, got, want)
	}
}

func marshal(t *testing.T, j Job) []byte {
	t.Helper()
	out, err := j.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return out
}

func TestGolden(t *testing.T) {
	cases := map[string]Job{
		"minimal.plist":  minimalJob(),
		"full.plist":     fullJob(),
		"escaping.plist": escapingJob(),
	}
	for name, job := range cases {
		t.Run(name, func(t *testing.T) {
			compareGolden(t, name, marshal(t, job))
		})
	}
}

func TestOutputIsDeterministicAndSorted(t *testing.T) {
	job := fullJob()
	first := marshal(t, job)
	for range 5 {
		if got := marshal(t, job); !bytes.Equal(got, first) {
			t.Fatalf("output differs between calls:\n%s\n%s", first, got)
		}
	}
	s := string(first)
	a, p, z := strings.Index(s, "ALPHA"), strings.Index(s, "PATH"), strings.Index(s, "ZED")
	if !(a >= 0 && a < p && p < z) {
		t.Errorf("env keys not sorted: %d %d %d", a, p, z)
	}
}

func decodeTexts(t *testing.T, data []byte) []string {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	var texts []string
	var current string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return texts
		}
		if err != nil {
			t.Fatalf("decode: %v\n%s", err, data)
		}
		switch v := tok.(type) {
		case xml.StartElement:
			current = v.Name.Local
		case xml.CharData:
			if current == "key" || current == "string" || current == "integer" {
				texts = append(texts, string(v))
			}
		case xml.EndElement:
			current = ""
		}
	}
}

func TestEscapingRoundTrip(t *testing.T) {
	job := escapingJob()
	got := decodeTexts(t, marshal(t, job))
	want := []string{"Label", job.Label, "ProgramArguments"}
	want = append(want, job.ProgramArguments...)
	want = append(want, "EnvironmentVariables", "A&B", job.EnvironmentVariables["A&B"], "K", job.EnvironmentVariables["K"])
	want = append(want, "StandardOutPath", job.StandardOutPath, "StandardErrorPath", job.StandardErrorPath)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip mismatch\ngot:  %q\nwant: %q", got, want)
	}
}

func TestMarshalRejectsInvalidJobs(t *testing.T) {
	structural := map[string]struct {
		mut  func(*Job)
		want string
	}{
		"empty label":       {func(j *Job) { j.Label = "" }, "Label"},
		"no arguments":      {func(j *Job) { j.ProgramArguments = nil }, "ProgramArguments"},
		"negative throttle": {func(j *Job) { j.ThrottleInterval = -1 }, "ThrottleInterval"},
		"empty env key":     {func(j *Job) { j.EnvironmentVariables = map[string]string{"": "v"} }, "EnvironmentVariables"},
	}
	for name, tc := range structural {
		t.Run(name, func(t *testing.T) {
			j := minimalJob()
			tc.mut(&j)
			_, err := j.Marshal()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want one naming %s", err, tc.want)
			}
		})
	}

	bad := map[string]string{
		"nul":         "a\x00b",
		"backspace":   "a\x08b",
		"unit sep":    "a\x1fb",
		"fffe":        "a" + string(rune(0xFFFE)) + "b",
		"ffff":        "a" + string(rune(0xFFFF)) + "b",
		"invalid utf": "a\xffb",
	}
	fields := map[string]struct {
		set  func(*Job, string)
		want string
	}{
		"label":     {func(j *Job, s string) { j.Label = s }, "Label"},
		"argument":  {func(j *Job, s string) { j.ProgramArguments = []string{"/bin/x", s} }, "ProgramArguments"},
		"env key":   {func(j *Job, s string) { j.EnvironmentVariables = map[string]string{s: "v"} }, "EnvironmentVariables"},
		"env value": {func(j *Job, s string) { j.EnvironmentVariables = map[string]string{"K": s} }, "EnvironmentVariables"},
		"process":   {func(j *Job, s string) { j.ProcessType = s }, "ProcessType"},
		"stdout":    {func(j *Job, s string) { j.StandardOutPath = s }, "StandardOutPath"},
		"stderr":    {func(j *Job, s string) { j.StandardErrorPath = s }, "StandardErrorPath"},
	}
	for fname, f := range fields {
		for bname, b := range bad {
			t.Run(fname+"/"+bname, func(t *testing.T) {
				j := minimalJob()
				f.set(&j, b)
				_, err := j.Marshal()
				if err == nil || !strings.Contains(err.Error(), f.want) {
					t.Errorf("error = %v, want one naming %s", err, f.want)
				}
			})
		}
	}
}

func TestInvalidEnvErrorIsDeterministic(t *testing.T) {
	j := minimalJob()
	j.EnvironmentVariables = map[string]string{"C": "ok", "B": "bad\x00", "A": "bad\x01", "D": "bad\x02"}
	for range 20 {
		_, err := j.Marshal()
		if err == nil || !strings.Contains(err.Error(), "[\"A\"]") {
			t.Fatalf("error = %v, want one naming key A", err)
		}
	}
}

func TestPlutilLint(t *testing.T) {
	plutil, err := exec.LookPath("plutil")
	if err != nil {
		t.Skip("plutil not available")
	}
	cases := map[string]Job{
		"minimal.plist":  minimalJob(),
		"full.plist":     fullJob(),
		"escaping.plist": escapingJob(),
	}
	dir := t.TempDir()
	for name, job := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, marshal(t, job), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(plutil, "-lint", path).CombinedOutput(); err != nil {
				t.Errorf("plutil -lint: %v: %s", err, out)
			}
		})
	}
}
