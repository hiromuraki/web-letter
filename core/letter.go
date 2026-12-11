package core

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

// maxLetterLineBytes 限制单行长度：Scanner 默认 64 KiB，超长行会被静默截断成半行。
const maxLetterLineBytes = 1 << 20

// Letter 是一封信的全部事实。PassCode 只用于校验，不会出现在任何响应里。
type Letter struct {
	Title    string
	Sign     string
	Avatar   string
	Music    string
	PassCode string
	Content  string
}

// ParseLetter 解析信件文件：第一个空行之前是 KEY: value 形式的头部，之后是正文。
// 正文逐行去首尾空白并丢弃空行，最后用换行拼接成一段文本。
func ParseLetter(r io.Reader) (Letter, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLetterLineBytes)

	var letter Letter
	var body []string
	inBody := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if !inBody {
			switch {
			case strings.HasPrefix(line, "TITLE:"):
				letter.Title = strings.TrimSpace(strings.TrimPrefix(line, "TITLE:"))
			case strings.HasPrefix(line, "SIGN:"):
				letter.Sign = strings.TrimSpace(strings.TrimPrefix(line, "SIGN:"))
			case strings.HasPrefix(line, "AVATAR:"):
				letter.Avatar = strings.TrimSpace(strings.TrimPrefix(line, "AVATAR:"))
			case strings.HasPrefix(line, "MUSIC:"):
				letter.Music = strings.TrimSpace(strings.TrimPrefix(line, "MUSIC:"))
			case strings.HasPrefix(line, "PASSCODE:"):
				letter.PassCode = strings.TrimSpace(strings.TrimPrefix(line, "PASSCODE:"))
			case line == "":
				inBody = true
			}

			continue
		}

		if line != "" {
			body = append(body, line)
		}
	}

	if err := scanner.Err(); err != nil {
		return Letter{}, fmt.Errorf("read letter: %w", err)
	}
	if letter.PassCode == "" {
		return Letter{}, errors.New("letter has no PASSCODE")
	}

	letter.Content = strings.Join(body, "\n")

	return letter, nil
}
