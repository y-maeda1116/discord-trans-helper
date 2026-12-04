package translator

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// fakeDeepL は DeepL API を模した httpDoer。検出言語を固定で返し、受け取ったリクエストを記録する。
type fakeDeepL struct {
	detected string
	requests []DeepLRequest
}

func (f *fakeDeepL) Do(req *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(req.Body)
	var r DeepLRequest
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	f.requests = append(f.requests, r)

	out, _ := json.Marshal(map[string]any{
		"translations": []map[string]string{
			{"text": "translated:" + r.TargetLang, "detected_source_language": f.detected},
		},
	})
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(string(out))),
	}, nil
}

func TestTranslateDirection(t *testing.T) {
	tests := []struct {
		name         string
		text         string
		detected     string
		wantTexts    string // 最終的な翻訳文
		wantRequests []DeepLRequest
	}{
		{
			name:      "ひらがなを含まない日本語（漢字のみ）は英語へ",
			text:      "了解",
			detected:  "JA",
			wantTexts: "translated:EN-US",
			wantRequests: []DeepLRequest{
				{Text: []string{"了解"}, TargetLang: "JA"},
				{Text: []string{"了解"}, SourceLang: "JA", TargetLang: "EN-US"},
			},
		},
		{
			name:      "カタカナのみの日本語は英語へ",
			text:      "コーヒー",
			detected:  "JA",
			wantTexts: "translated:EN-US",
			wantRequests: []DeepLRequest{
				{Text: []string{"コーヒー"}, TargetLang: "JA"},
				{Text: []string{"コーヒー"}, SourceLang: "JA", TargetLang: "EN-US"},
			},
		},
		{
			name:      "英語は日本語へ（再リクエストなし）",
			text:      "Hello",
			detected:  "EN",
			wantTexts: "translated:JA",
			wantRequests: []DeepLRequest{
				{Text: []string{"Hello"}, TargetLang: "JA"},
			},
		},
		{
			name:      "中国語は日本語へ（日本語と誤判定しない）",
			text:      "你好",
			detected:  "ZH",
			wantTexts: "translated:JA",
			wantRequests: []DeepLRequest{
				{Text: []string{"你好"}, TargetLang: "JA"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeDeepL{detected: tt.detected}
			got, detected, err := translate(fake, "http://deepl.test", tt.text, "key")
			if err != nil {
				t.Fatalf("translate() error = %v", err)
			}
			if got != tt.wantTexts {
				t.Errorf("translated = %q, want %q", got, tt.wantTexts)
			}
			if detected != tt.detected {
				t.Errorf("detected = %q, want %q", detected, tt.detected)
			}
			if len(fake.requests) != len(tt.wantRequests) {
				t.Fatalf("requests = %d, want %d: %+v", len(fake.requests), len(tt.wantRequests), fake.requests)
			}
			for i, want := range tt.wantRequests {
				g := fake.requests[i]
				if g.SourceLang != want.SourceLang || g.TargetLang != want.TargetLang || g.Text[0] != want.Text[0] {
					t.Errorf("request[%d] = %+v, want %+v", i, g, want)
				}
			}
		})
	}
}

func TestTranslateAPIError(t *testing.T) {
	client := doerFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader("forbidden"))}, nil
	})
	if _, _, err := translate(client, "http://deepl.test", "Hello", "bad"); err == nil {
		t.Fatal("expected error for non-200 response")
	}
}

type doerFunc func(*http.Request) (*http.Response, error)

func (f doerFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }
