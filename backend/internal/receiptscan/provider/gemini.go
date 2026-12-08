package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
)

type gemini struct{ c Config }

func (g *gemini) Name() string  { return "gemini" }
func (g *gemini) Model() string { return g.c.Model }

func (g *gemini) Call(ctx context.Context, prompt string, images []Image) (string, Usage, error) {
	base := g.c.BaseURL
	if base == "" {
		base = "https://generativelanguage.googleapis.com"
	}
	parts := []map[string]any{{"text": prompt}}
	for _, im := range images {
		parts = append(parts, map[string]any{"inline_data": map[string]string{"mime_type": im.MIME, "data": base64.StdEncoding.EncodeToString(im.Data)}})
	}
	body := map[string]any{
		"contents":         []any{map[string]any{"parts": parts}},
		"generationConfig": map[string]any{"responseMimeType": "application/json", "temperature": 0},
	}
	u := base + "/v1beta/models/" + url.PathEscape(g.c.Model) + ":generateContent"
	data, err := doJSON(ctx, g.c.Client, u, map[string]string{"x-goog-api-key": g.c.APIKey}, body)
	if err != nil {
		return "", Usage{}, err
	}
	var r struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		Usage struct {
			In  int `json:"promptTokenCount"`
			Out int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return "", Usage{}, err
	}
	u2 := Usage{In: r.Usage.In, Out: r.Usage.Out}
	if len(r.Candidates) == 0 || len(r.Candidates[0].Content.Parts) == 0 {
		return "", u2, errors.New("empty gemini response")
	}
	return r.Candidates[0].Content.Parts[0].Text, u2, nil
}
