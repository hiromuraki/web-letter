package api

import (
	"net/http"

	"web-letter/httpx"
)

// letterResponse 是信件接口的响应：口令不在其中，附件地址已签成短时链接。
type letterResponse struct {
	Title   string `json:"title"`
	Avatar  string `json:"avatar"`
	Content string `json:"content"`
	Sign    string `json:"sign"`
	Music   string `json:"music"`
}

func (s *server) handleLetter(w http.ResponseWriter, r *http.Request) {
	letter, ok := s.opts.App.Letter()
	if !ok {
		s.fail(w, r, failLetterUnavailable)

		return
	}

	httpx.SetLanguageHeaders(w, s.language(r))
	httpx.WriteJSON(w, s.logger(), http.StatusOK, letterResponse{
		Title:   letter.Title,
		Avatar:  s.opts.App.AssetURL(letter.Avatar),
		Content: letter.Content,
		Sign:    letter.Sign,
		Music:   s.opts.App.AssetURL(letter.Music),
	})
}
