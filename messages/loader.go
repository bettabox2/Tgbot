package messages

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// LoadDir loads all YAML files from dir into the registry.
// Each file may be a flat map (key: "text") or a nested map that is
// flattened using dot notation (group.subkey: "text").
func (r *Registry) LoadDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("messages: LoadDir %q: %w", dir, err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if ext := filepath.Ext(name); ext != ".yaml" && ext != ".yml" {
			continue
		}
		path := filepath.Join(dir, name)
		if err := r.loadFile(path); err != nil {
			return err
		}
	}
	return nil
}

func (r *Registry) loadFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("messages: read %q: %w", path, err)
	}

	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("messages: parse %q: %w", path, err)
	}

	flat := flattenYAML("", raw)
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, v := range flat {
		r.messages[k] = v
	}
	return nil
}

// flattenYAML recursively flattens a nested map into dot-separated keys.
func flattenYAML(prefix string, m map[string]any) map[string]string {
	out := make(map[string]string)
	for k, v := range m {
		full := k
		if prefix != "" {
			full = prefix + "." + k
		}
		switch val := v.(type) {
		case map[string]any:
			for ik, iv := range flattenYAML(full, val) {
				out[ik] = iv
			}
		case string:
			out[full] = val
		default:
			out[full] = strings.TrimSpace(fmt.Sprintf("%v", val))
		}
	}
	return out
}
