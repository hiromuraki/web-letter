// Package i18n 渲染面向用户的文案：语言文件内嵌进二进制，键即文案。
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

// Language 是后端认可的两种语言；其它中文变体一律归到 zh-cn。
type Language string

const (
	Chinese Language = "zh-cn"
	English Language = "en-us"

	Default = Chinese

	langExt = ".lang"
)

//go:embed *.lang
var langFiles embed.FS

// messages 是内嵌 *.lang 解析出来的文案表，键为文件名去掉扩展名。
var messages = load(langFiles)

// load 在进程启动前把全部语言文件读进内存：内嵌文件坏了属于构建缺陷，当场 panic。
func load(files fs.FS) map[Language]map[string]string {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		panic(fmt.Sprintf("read embedded language files: %v", err))
	}

	loaded := make(map[Language]map[string]string, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, langExt) {
			continue
		}

		raw, err := fs.ReadFile(files, name)
		if err != nil {
			panic(fmt.Sprintf("read %s: %v", name, err))
		}

		var table map[string]string
		if err := json.Unmarshal(raw, &table); err != nil {
			panic(fmt.Sprintf("parse %s: %v", name, err))
		}

		loaded[Language(strings.TrimSuffix(name, langExt))] = table
	}

	// 缺一种语言不算「少文案」而是配置坏了：T 会原样返回键名，等于把键名端给用户。
	for _, required := range []Language{Chinese, English} {
		if _, ok := loaded[required]; !ok {
			panic(fmt.Sprintf("missing embedded language file: %s%s", required, langExt))
		}
	}

	return loaded
}

// T 渲染文案，{0}、{1} 依次换成 args；未配置的键原样返回键名，漏配要能一眼看见。
func T(lang Language, key string, args ...any) string {
	text, ok := messages[lang][key]
	if !ok {
		return key
	}

	for index, arg := range args {
		text = strings.ReplaceAll(text, "{"+strconv.Itoa(index)+"}", fmt.Sprint(arg))
	}

	return text
}

// Parse 把 Accept-Language 或 lang 参数里的单个标签归一化。
func Parse(value string) (Language, bool) {
	base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(value)), "-")

	switch base {
	case "zh":
		return Chinese, true
	case "en":
		return English, true
	default:
		return "", false
	}
}

// Negotiate 按 q 值挑一种语言；都不认识或没给 q 时用默认语言。
func Negotiate(header string) Language {
	best := Default
	bestQuality := -1.0

	for part := range strings.SplitSeq(header, ",") {
		tag, quality := splitQuality(part)
		if tag == "" {
			continue
		}

		lang, ok := Parse(tag)
		if !ok {
			if tag != "*" {
				continue
			}
			lang = Default
		}
		if quality > bestQuality {
			best, bestQuality = lang, quality
		}
	}

	return best
}

// splitQuality 拆出「标签 + q 值」；q=0 表示客户端不接受，直接丢弃。
func splitQuality(part string) (string, float64) {
	fields := strings.Split(part, ";")
	tag := strings.TrimSpace(fields[0])
	quality := 1.0

	for _, param := range fields[1:] {
		key, value, found := strings.Cut(strings.TrimSpace(param), "=")
		if !found || !strings.EqualFold(strings.TrimSpace(key), "q") {
			continue
		}

		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return "", 0
		}
		quality = parsed
	}

	if quality <= 0 || tag == "" {
		return "", 0
	}

	return tag, quality
}
