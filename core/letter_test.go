package core

import (
	"strings"
	"testing"
)

func TestParseLetter(t *testing.T) {
	raw := "TITLE:标题\nSIGN:署名\nAVATAR:avatar.jpg\nMUSIC:music.mp3\nPASSCODE:OPEN\n\n第一段\n\n  第二段  \n"

	letter, err := ParseLetter(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse letter: %v", err)
	}

	if letter.Title != "标题" || letter.Sign != "署名" || letter.Avatar != "avatar.jpg" || letter.Music != "music.mp3" {
		t.Fatalf("unexpected header: %+v", letter)
	}
	if letter.PassCode != "OPEN" {
		t.Fatalf("passcode = %q", letter.PassCode)
	}
	if letter.Content != "第一段\n第二段" {
		t.Fatalf("content = %q", letter.Content)
	}
}

func TestParseLetterRequiresPasscode(t *testing.T) {
	if _, err := ParseLetter(strings.NewReader("TITLE:只有标题\n\n正文\n")); err == nil {
		t.Fatal("expected an error for a letter without PASSCODE")
	}
}

func TestParseLetterWithoutBody(t *testing.T) {
	letter, err := ParseLetter(strings.NewReader("PASSCODE:OPEN\n\n"))
	if err != nil {
		t.Fatalf("parse letter: %v", err)
	}
	if letter.Content != "" {
		t.Fatalf("content = %q, want empty", letter.Content)
	}
}
