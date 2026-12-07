package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

// openAI gọi dịch vụ theo chuẩn OpenAI chat/completions (ocr_base_url, vd https://host/v1).
type openAI struct{ c Config }

func (o *openAI) Name() string  { return "openai_compat" }
func (o *openAI) Model() string { return o.c.Model }

func (o *openAI) Call(ctx context.Context, prompt string, images []Image) (string, Usage, error) {
	content := []map[string]any{{"type": "text", "text": prompt}}
	for _, im := range images {
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]string{"url": "data:" + im.MIME + ";base64," + base64.StdEncoding.EncodeToString(im.Data)}})
	}
	body := map[string]any{
		"model": o.c.Model, "temperature": 0,
		"response_format": map[string]string{"type": "json_object"},
		"messages":        []any{map[string]any{"role": "user", "content": content}},
	}
	data, err := doJSON(ctx, o.c.Client, strings.TrimRight(o.c.BaseURL, "/")+"/chat/completions", map[string]string{"Authorization": "Bearer " + o.c.APIKey}, body)
	if err != nil {
		return "", Usage{}, err
	}
	var r struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			In  int `json:"prompt_tokens"`
			Out int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return "", Usage{}, err
	}
	u := Usage{In: r.Usage.In, Out: r.Usage.Out}
	if len(r.Choices) == 0 || r.Choices[0].Message.Content == "" {
		return "", u, errors.New("empty openai response")
	}
	return r.Choices[0].Message.Content, u, nil
}
