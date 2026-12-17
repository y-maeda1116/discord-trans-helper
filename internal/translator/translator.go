package translator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/bwmarrin/discordgo"
)

// DeepL API endpoints
const (
	deepLAPIURL = "https://api-free.deepl.com/v2/translate"
	// DeepL ProのURL: "https://api.deepl.com/v2/translate"
)

// DeepLRequest represents a request to DeepL API
type DeepLRequest struct {
	Text       []string `json:"text"`
	SourceLang string   `json:"source_lang,omitempty"`
	TargetLang string   `json:"target_lang"`
}

// DeepLResponse represents a response from DeepL API
type DeepLResponse struct {
	Translations []struct {
		Text               string `json:"text"`
		DetectedSourceLang string `json:"detected_source_language"`
	} `json:"translations"`
}

// httpDoer は HTTP リクエストを送る最小のインターフェース（テストで差し替える）。
type httpDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// requestTranslation は DeepL API に 1 回リクエストし、翻訳文と検出言語を返す。
// sourceLang が空なら DeepL の自動判定に任せる。
func requestTranslation(client httpDoer, apiURL, text, apiKey, sourceLang, targetLang string) (string, string, error) {
	reqBody := DeepLRequest{
		Text:       []string{text},
		SourceLang: sourceLang,
		TargetLang: targetLang,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequest("POST", apiURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "DeepL-Auth-Key "+apiKey)

	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("failed to send request: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			log.Printf("failed to close response body: %v", cerr)
		}
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("DeepL API error: %s", string(body))
	}

	var result DeepLResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", "", fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if len(result.Translations) == 0 {
		return "", "", fmt.Errorf("no translations returned")
	}

	return result.Translations[0].Text, result.Translations[0].DetectedSourceLang, nil
}

// translate は翻訳元言語を DeepL の自動判定に任せて翻訳する。
// まず日本語へ翻訳し、検出言語が日本語だった場合は英語 (EN-US) へ再リクエストする。
func translate(client httpDoer, apiURL, text, apiKey string) (string, string, error) {
	translated, detected, err := requestTranslation(client, apiURL, text, apiKey, "", "JA")
	if err != nil {
		return "", "", err
	}
	if detected != "JA" {
		return translated, detected, nil
	}
	translated, _, err = requestTranslation(client, apiURL, text, apiKey, "JA", "EN-US")
	if err != nil {
		return "", "", err
	}
	return translated, detected, nil
}

// Translate translates text using DeepL API.
// 日本語なら英語へ、それ以外なら日本語へ翻訳し、翻訳文と検出した翻訳元言語を返す。
func Translate(text, apiKey string) (string, string, error) {
	return translate(&http.Client{}, deepLAPIURL, text, apiKey)
}

// HandleTranslate handles the translate slash command
func HandleTranslate(s *discordgo.Session, i *discordgo.InteractionCreate, apiKey string) {
	// Get the message from interaction data
	message := i.ApplicationCommandData().Resolved.Messages[i.ApplicationCommandData().TargetID]
	content := message.Content

	if content == "" {
		if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Flags:   discordgo.MessageFlagsEphemeral,
				Content: "翻訳対象のメッセージが見つかりません",
			},
		}); err != nil {
			log.Printf("failed to respond to interaction: %v", err)
		}
		return
	}

	// Send thinking response
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Flags: discordgo.MessageFlagsEphemeral,
		},
	}); err != nil {
		return
	}

	// Translate the message
	translatedText, detectedLang, err := Translate(content, apiKey)
	if err != nil {
		if _, eerr := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
			Content: &[]string{fmt.Sprintf("翻訳に失敗しました: %v", err)}[0],
		}); eerr != nil {
			log.Printf("failed to edit interaction response: %v", eerr)
		}
		return
	}

	// Send translated message
	if _, err := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
		Content: &[]string{fmt.Sprintf("🌐 翻訳結果\n\n原文(%s):\n```\n%s\n```\n\n翻訳:\n```\n%s\n```", detectedLang, content, translatedText)}[0],
	}); err != nil {
		log.Printf("failed to edit interaction response: %v", err)
	}
}
