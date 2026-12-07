// otpauth2config converts otpauth URI lines into the application's YAML format.
// Usage: go run ./cmd/otpauth2config <input-file> <group[,group...]>
package main

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

type generatedConfig struct {
	Groups []generatedGroup `yaml:"groups"`
}

type generatedGroup struct {
	Name string       `yaml:"name"`
	Keys []generatedKey `yaml:"keys"`
}

type generatedKey struct {
	Name   string `yaml:"name"`
	Secret string `yaml:"secret"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
	fmt.Fprintln(os.Stderr, "错误:", err)
	os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("用法: go run ./cmd/otpauth2config <文件名> <group[,group...]>")
	}

	inputName := args[0]
	input, err := os.Open(inputName)
	if err != nil {
		return fmt.Errorf("打开文件 %q: %w", inputName, err)
	}
	defer input.Close()

	requested := strings.Split(args[1], ",")
	groups := make([]generatedGroup, 0, len(requested))
	groupIndex := make(map[string]int, len(requested))
	for _, name := range requested {
		name = strings.TrimSpace(name)
		if name == "" {
			return fmt.Errorf("group 名称不能为空")
		}
		key := strings.Map(unicode.ToLower, name)
		if _, exists := groupIndex[key]; exists {
			continue
		}
		groupIndex[key] = len(groups)
		groups = append(groups, generatedGroup{Name: name, Keys: []generatedKey{}})
	}

	scanner := bufio.NewScanner(input)
	// Allow unusually long URI lines.
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		uri, err := url.Parse(line)
		if err != nil || uri.Scheme != "otpauth" || uri.Host != "totp" {
			return fmt.Errorf("第 %d 行不是有效的 otpauth://totp URI", lineNo)
		}

		label := strings.TrimPrefix(uri.EscapedPath(), "/")
		label, err = url.PathUnescape(label)
		if err != nil {
			return fmt.Errorf("第 %d 行的账号标签编码无效: %w", lineNo, err)
		}
		issuer := uri.Query().Get("issuer")
		account := label
		if before, after, found := strings.Cut(label, ":"); found {
			if issuer == "" {
				issuer = before
			}
			account = after
		} else if issuer == "" {
			// Some authenticator exports use the provider alone as the label.
			issuer = label
		}
		if issuer == "" {
			return fmt.Errorf("第 %d 行缺少 issuer/group", lineNo)
		}
		idx, selected := groupIndex[strings.Map(unicode.ToLower, issuer)]
		if !selected {
			continue
		}
		secret := uri.Query().Get("secret")
		if secret == "" {
			return fmt.Errorf("第 %d 行缺少 secret", lineNo)
		}
		name := account
		if len(name) > 4 {
			name = name[:4]
		}
		groups[idx].Keys = append(groups[idx].Keys, generatedKey{Name: name, Secret: secret})
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("读取文件: %w", err)
	}

	var output strings.Builder
	encoder := yaml.NewEncoder(&output)
	encoder.SetIndent(2)
	if err := encoder.Encode(generatedConfig{Groups: groups}); err != nil {
		return fmt.Errorf("生成 YAML: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return fmt.Errorf("生成 YAML: %w", err)
	}
	if _, err := fmt.Print(output.String()); err != nil {
		return fmt.Errorf("写入标准输出: %w", err)
	}
	return nil
}
