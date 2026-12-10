package framework

import (
	"encoding/json"
	"fmt"
	"strings"
)

// CloneValues deep-copies chart values so a test can override them safely.
func CloneValues(values map[string]any) (map[string]any, error) {
	data, err := json.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("encode values: %w", err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("decode values: %w", err)
	}
	return out, nil
}

// SetValue sets a dotted path such as "source.allowedImage", creating maps as needed.
func SetValue(values map[string]any, path string, v any) error {
	keys := strings.Split(path, ".")
	m := values
	for _, k := range keys[:len(keys)-1] {
		next, ok := m[k]
		if !ok {
			child := map[string]any{}
			m[k] = child
			m = child
			continue
		}
		child, ok := next.(map[string]any)
		if !ok {
			return fmt.Errorf("value %q is not a map", k)
		}
		m = child
	}
	m[keys[len(keys)-1]] = v
	return nil
}

// RegistryHost returns an image reference's registry host without its port.
func RegistryHost(image string) string {
	host, _, _ := strings.Cut(image, "/")
	host, _, _ = strings.Cut(host, ":")
	return host
}
