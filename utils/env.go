package utils

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	log "charm.land/log/v2"
)

const DotEnvFile = ".env"

const EnvJSONFile = "env.json"

func unescapeDoubleQuoted(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	escaped := false
	for _, r := range s {
		if escaped {
			if r != '"' && r != '\\' {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		b.WriteRune(r)
	}
	if escaped {
		b.WriteByte('\\')
	}
	return b.String()
}

func ParseDotEnv(path string) (map[string]string, error) {
	if path == "" {
		path = DotEnvFile
	}
	m := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return m, nil
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if key, val, ok := strings.Cut(line, "="); ok {
			key = strings.TrimSpace(key)
			val = strings.TrimSpace(val)
			if len(val) >= 2 {
				if val[0] == '"' && val[len(val)-1] == '"' {
					val = unescapeDoubleQuoted(val[1 : len(val)-1])
				} else if val[0] == '\'' && val[len(val)-1] == '\'' {
					val = val[1 : len(val)-1]
				}
			}
			if key != "" {
				m[key] = val
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return m, nil
}

func ParseEnvJSON(path string) (map[string]string, error) {
	if path == "" {
		path = EnvJSONFile
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	// Empty file
	if len(strings.TrimSpace(string(b))) == 0 {
		return map[string]string{}, nil
	}
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		log.Error("parsing env json", "path", path, "err", err)
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	if m == nil {
		m = map[string]string{}
	}
	return m, nil
}

func AppendToDotEnv(path string, pending map[string]string) error {
	if len(pending) == 0 {
		return nil
	}
	if path == "" {
		path = DotEnvFile
	}

	existing, err := ParseDotEnv(path)
	if err != nil {
		return err
	}

	filtered := map[string]string{}
	for k, v := range pending {
		if _, ok := existing[k]; !ok {
			filtered[k] = v
		}
	}
	if len(filtered) == 0 {
		return nil
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		b, err := os.ReadFile(path)
		if err == nil && len(b) > 0 && b[len(b)-1] != '\n' {
			if _, err := f.WriteString("\n"); err != nil {
				return err
			}
		}
	}

	keys := make([]string, 0, len(filtered))
	for k := range filtered {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	w := bufio.NewWriter(f)
	for _, k := range keys {
		v := filtered[k]
		needsQuote := strings.ContainsAny(v, " \t#\"'") || strings.Contains(v, "\n")
		if needsQuote {
			escaped := strings.ReplaceAll(v, `\`, `\\`)
			escaped = strings.ReplaceAll(escaped, `"`, `\"`)
			v = `"` + escaped + `"`
		}
		if _, err := fmt.Fprintf(w, "%s=%s\n", k, v); err != nil {
			return err
		}
	}
	return w.Flush()
}
