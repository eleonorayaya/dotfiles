package launchd

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"unicode/utf8"
)

const (
	xmlHeader    = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"
	plistDoctype = "<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n"
	plistOpen    = "<plist version=\"1.0\">\n"
	plistClose   = "\n</plist>\n"
)

var errInvalidXMLChar = errors.New("contains a character invalid in XML")

type Job struct {
	Label                string
	ProgramArguments     []string
	EnvironmentVariables map[string]string
	RunAtLoad            bool
	KeepAlive            bool
	ThrottleInterval     int
	ProcessType          string
	StandardOutPath      string
	StandardErrorPath    string
}

func validXMLRune(r rune) bool {
	switch {
	case r == 0x9 || r == 0xA || r == 0xD:
		return true
	case r >= 0x20 && r <= 0xD7FF:
		return true
	case r >= 0xE000 && r <= 0xFFFD:
		return true
	case r >= 0x10000 && r <= 0x10FFFF:
		return true
	}
	return false
}

func checkString(s string) error {
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		if (r == utf8.RuneError && w == 1) || !validXMLRune(r) {
			return fmt.Errorf("%w at byte %d", errInvalidXMLChar, i)
		}
		i += w
	}
	return nil
}

func (j Job) envKeys() []string {
	keys := make([]string, 0, len(j.EnvironmentVariables))
	for k := range j.EnvironmentVariables {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (j Job) validate() error {
	if j.Label == "" {
		return errors.New("Label is required")
	}
	if len(j.ProgramArguments) == 0 {
		return errors.New("ProgramArguments is required")
	}
	if j.ThrottleInterval < 0 {
		return fmt.Errorf("ThrottleInterval must not be negative, got %d", j.ThrottleInterval)
	}
	if err := checkString(j.Label); err != nil {
		return fmt.Errorf("Label: %w", err)
	}
	for i, arg := range j.ProgramArguments {
		if err := checkString(arg); err != nil {
			return fmt.Errorf("ProgramArguments[%d]: %w", i, err)
		}
	}
	for _, k := range j.envKeys() {
		v := j.EnvironmentVariables[k]
		if k == "" {
			return errors.New("EnvironmentVariables has an empty key")
		}
		if err := checkString(k); err != nil {
			return fmt.Errorf("EnvironmentVariables key %q: %w", k, err)
		}
		if err := checkString(v); err != nil {
			return fmt.Errorf("EnvironmentVariables[%q]: %w", k, err)
		}
	}
	if err := checkString(j.ProcessType); err != nil {
		return fmt.Errorf("ProcessType: %w", err)
	}
	if err := checkString(j.StandardOutPath); err != nil {
		return fmt.Errorf("StandardOutPath: %w", err)
	}
	if err := checkString(j.StandardErrorPath); err != nil {
		return fmt.Errorf("StandardErrorPath: %w", err)
	}
	return nil
}

type writer struct {
	enc *xml.Encoder
	err error
}

func (w *writer) token(t xml.Token) {
	if w.err == nil {
		w.err = w.enc.EncodeToken(t)
	}
}

func (w *writer) start(name string) {
	w.token(xml.StartElement{Name: xml.Name{Local: name}})
}

func (w *writer) end(name string) {
	w.token(xml.EndElement{Name: xml.Name{Local: name}})
}

func (w *writer) text(name, value string) {
	w.start(name)
	w.token(xml.CharData(value))
	w.end(name)
}

func (w *writer) key(name string) {
	w.text("key", name)
}

func (w *writer) boolean(name string) {
	w.start(name)
	w.end(name)
}

func (j Job) Marshal() ([]byte, error) {
	if err := j.validate(); err != nil {
		return nil, fmt.Errorf("invalid launchd job: %w", err)
	}

	var buf bytes.Buffer
	buf.WriteString(xmlHeader)
	buf.WriteString(plistDoctype)
	buf.WriteString(plistOpen)

	enc := xml.NewEncoder(&buf)
	enc.Indent("", "\t")
	w := &writer{enc: enc}

	w.start("dict")
	w.key("Label")
	w.text("string", j.Label)

	w.key("ProgramArguments")
	w.start("array")
	for _, arg := range j.ProgramArguments {
		w.text("string", arg)
	}
	w.end("array")

	if len(j.EnvironmentVariables) > 0 {
		w.key("EnvironmentVariables")
		w.start("dict")
		for _, k := range j.envKeys() {
			w.key(k)
			w.text("string", j.EnvironmentVariables[k])
		}
		w.end("dict")
	}

	if j.RunAtLoad {
		w.key("RunAtLoad")
		w.boolean("true")
	}
	if j.KeepAlive {
		w.key("KeepAlive")
		w.boolean("true")
	}
	if j.ThrottleInterval != 0 {
		w.key("ThrottleInterval")
		w.text("integer", strconv.Itoa(j.ThrottleInterval))
	}
	if j.ProcessType != "" {
		w.key("ProcessType")
		w.text("string", j.ProcessType)
	}
	if j.StandardOutPath != "" {
		w.key("StandardOutPath")
		w.text("string", j.StandardOutPath)
	}
	if j.StandardErrorPath != "" {
		w.key("StandardErrorPath")
		w.text("string", j.StandardErrorPath)
	}
	w.end("dict")

	if w.err != nil {
		return nil, fmt.Errorf("failed to encode launchd job: %w", w.err)
	}
	if err := enc.Flush(); err != nil {
		return nil, fmt.Errorf("failed to flush launchd job: %w", err)
	}
	buf.WriteString(plistClose)
	return buf.Bytes(), nil
}
