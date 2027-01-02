package alias

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/todda86/yaks/pkg/kubeconfig"
	"gopkg.in/yaml.v3"
)

// Set adds or replaces an alias in the config file at path, creating the file
// if needed. It returns the previous target, or "" for a new alias.
func Set(path, name, target string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	return update(path, name, &target)
}

// Remove deletes an alias from the config file at path and returns its target.
func Remove(path, name string) (string, error) {
	return update(path, name, nil)
}

// update changes one alias; a nil target removes it. Only the lines concerned
// are touched, because re-encoding the YAML would drop the user's blank lines
// and indentation. The result is parsed again and must differ from the original
// in that alias alone, otherwise nothing is written.
func update(path, name string, target *string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("failed to read config %s: %w", path, err)
	}
	cfg, err := parse(data)
	if err != nil {
		return "", fmt.Errorf("failed to parse config %s: %w", path, err)
	}

	previous, exists := cfg.Aliases[name]
	if target == nil && !exists {
		return "", fmt.Errorf("alias %q not found", name)
	}
	if target != nil && exists && previous == *target {
		return previous, nil
	}

	want := map[string]string{}
	for k, v := range cfg.Aliases {
		want[k] = v
	}
	if target == nil {
		delete(want, name)
	} else {
		want[name] = *target
	}

	out, err := rewrite(string(data), name, target)
	if err == nil {
		err = verify(data, []byte(out), want)
	}
	if err != nil {
		return "", fmt.Errorf("cannot safely change %s, please edit its aliases by hand: %w", path, err)
	}

	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", fmt.Errorf("failed to create config directory: %w", err)
	}
	if err := kubeconfig.WriteFileAtomic(path, []byte(out)); err != nil {
		return "", fmt.Errorf("failed to write config %s: %w", path, err)
	}
	return previous, nil
}

func rewrite(text, name string, target *string) (string, error) {
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += eol
	}
	entry := ""
	if target != nil {
		k, err := scalar(name)
		if err != nil {
			return "", err
		}
		v, err := scalar(*target)
		if err != nil {
			return "", err
		}
		entry = k + ": " + v
	}

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return "", err
	}
	var key, value *yaml.Node
	if len(doc.Content) > 0 {
		root := doc.Content[0]
		if root.Kind != yaml.MappingNode || root.Style&yaml.FlowStyle != 0 {
			return "", fmt.Errorf("unexpected file layout")
		}
		key, value = find(root, "aliases")
	}

	// No aliases section yet
	if key == nil {
		if text != "" {
			text += eol
		}
		return text + "aliases:" + eol + "  " + entry + eol, nil
	}

	lines := strings.SplitAfter(text, "\n") // line n is lines[n-1]
	replace := func(line, count int, with ...string) string {
		result := append([]string{}, lines[:line-1]...)
		result = append(result, with...)
		return strings.Join(append(result, lines[line-1+count:]...), "")
	}
	indent := func(n *yaml.Node) string { return strings.Repeat(" ", n.Column-1) }

	// Empty section: "aliases:", "aliases: {}" or "aliases: null"
	if len(value.Content) == 0 {
		header := lines[key.Line-1]
		if value.Kind == yaml.MappingNode || value.Value != "" {
			header = indent(key) + "aliases:" + eol
		}
		return replace(key.Line, 1, header, indent(key)+"  "+entry+eol), nil
	}
	if value.Kind != yaml.MappingNode || value.Style&yaml.FlowStyle != 0 {
		return "", fmt.Errorf("the aliases are not listed one per line")
	}

	oldKey, oldValue := find(value, name)
	switch {
	case oldKey == nil:
		last := value.Content[len(value.Content)-1]
		return replace(last.Line+1, 0, indent(value.Content[0])+entry+eol), nil
	case target != nil:
		if oldValue.LineComment != "" {
			entry += "  " + oldValue.LineComment
		}
		return replace(oldKey.Line, 1, indent(oldKey)+entry+eol), nil
	case len(value.Content) == 2:
		// Last alias: an empty section is valid and keeps any comments in place
		lines[key.Line-1] = indent(key) + "aliases: {}" + eol
		return replace(oldKey.Line, 1), nil
	default:
		return replace(oldKey.Line, 1), nil
	}
}

// verify checks that after holds the wanted aliases and is otherwise the same
// as before.
func verify(before, after []byte, want map[string]string) error {
	cfg, err := parse(after)
	if err != nil {
		return err
	}
	if len(cfg.Aliases) != len(want) {
		return fmt.Errorf("unexpected file layout")
	}
	for name, target := range want {
		if got, ok := cfg.Aliases[name]; !ok || got != target {
			return fmt.Errorf("unexpected file layout")
		}
	}

	var a, b map[string]any
	if err := yaml.Unmarshal(before, &a); err != nil {
		return err
	}
	if err := yaml.Unmarshal(after, &b); err != nil {
		return err
	}
	delete(a, "aliases")
	delete(b, "aliases")
	if len(a) != len(b) || len(a) > 0 && !reflect.DeepEqual(a, b) {
		return fmt.Errorf("unexpected file layout")
	}
	return nil
}

func find(mapping *yaml.Node, name string) (key, value *yaml.Node) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == name {
			return mapping.Content[i], mapping.Content[i+1]
		}
	}
	return nil, nil
}

// scalar encodes s as YAML, quoted where needed.
func scalar(s string) (string, error) {
	out, err := yaml.Marshal(s)
	return strings.TrimSuffix(string(out), "\n"), err
}
