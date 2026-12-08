package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

type anthropic struct{ c Config }

func (a *anthropic) Name() string  { return "anthropic" }
func (a *anthropic) Model() string { return a.c.Model }

func (a *anthropic) Call(ctx context.Context, prompt string, images []Image) (string, Usage, error) {
	base := a.c.BaseURL
	if base == "" {
		base = "https://api.anthropic.com"
	}
	content := []map[string]any{}
	for _, im := range images {
		content = append(content, map[string]any{"type": "image", "source": map[string]string{"type": "base64", "media_type": im.MIME, "data": base64.StdEncoding.EncodeToString(im.Data)}})
	}
	content = append(content, map[string]any{"type": "text", "text": prompt})
	body := map[string]any{
		"model": a.c.Model, "max_tokens": 4096, "temperature": 0,
		"messages": []any{map[string]any{"role": "user", "content": content}},
	}
	data, err := doJSON(ctx, a.c.Client, base+"/v1/messages", map[string]string{"x-api-key": a.c.APIKey, "anthropic-version": "2023-06-01"}, body)
	if err != nil {
		return "", Usage{}, err
	}
	var r struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			In  int `json:"input_tokens"`
			Out int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return "", Usage{}, err
	}
	u := Usage{In: r.Usage.In, Out: r.Usage.Out}
	var sb strings.Builder
	for _, c := range r.Content {
		if c.Type == "text" {
			sb.WriteString(c.Text)
		}
	}
	if sb.Len() == 0 {
		return "", u, errors.New("empty anthropic response")
	}
	return sb.String(), u, nil
}
