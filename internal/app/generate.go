package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/yagnikpt/flashback/internal/config"
	"github.com/yagnikpt/flashback/internal/utils"
	"google.golang.org/genai"
)

const EmbeddingDimensions int32 = 768

func (app *App) generationModel() string {
	if app.Config.Model != "" {
		return app.Config.Model
	}
	return config.DefaultModel
}

func (app *App) embeddingModel() string {
	if app.Config.EmbeddingModel != "" {
		return app.Config.EmbeddingModel
	}
	return config.DefaultEmbeddingModel
}

// BuildEmbeddingDocument formats note content and semantic metadata into clean, deterministic text for embedding.
func BuildEmbeddingDocument(content string, metadata map[string]string) string {
	var parts []string
	if trimmed := strings.TrimSpace(content); trimmed != "" {
		parts = append(parts, trimmed)
	}

	if len(metadata) == 0 {
		return strings.Join(parts, "\n")
	}

	if tldr := strings.TrimSpace(metadata["tldr"]); tldr != "" {
		parts = append(parts, tldr)
	}
	if desc := strings.TrimSpace(metadata["description"]); desc != "" && desc != strings.TrimSpace(metadata["tldr"]) {
		parts = append(parts, desc)
	}
	if rawTags := strings.TrimSpace(metadata["tags"]); rawTags != "" && rawTags != "[]" {
		var tags []string
		normalized := strings.ReplaceAll(rawTags, `'`, `"`)
		if err := json.Unmarshal([]byte(normalized), &tags); err == nil {
			if len(tags) > 0 {
				parts = append(parts, "Tags: "+strings.Join(tags, ", "))
			}
		} else {
			parts = append(parts, "Tags: "+rawTags)
		}
	}

	var extraKeys []string
	for k := range metadata {
		switch k {
		case "tldr", "description", "tags", "image", "image_main":
			continue
		default:
			extraKeys = append(extraKeys, k)
		}
	}
	sort.Strings(extraKeys)
	for _, k := range extraKeys {
		if v := strings.TrimSpace(metadata[k]); v != "" {
			parts = append(parts, fmt.Sprintf("%s: %s", k, v))
		}
	}

	return strings.Join(parts, "\n")
}

func formatEmbeddingInput(content, taskType string) string {
	switch taskType {
	case "RETRIEVAL_QUERY":
		return "task: search result | query: " + content
	case "RETRIEVAL_DOCUMENT":
		return "title: none | text: " + content
	default:
		return content
	}
}

func normalizeGenAIError(err error) error {
	var apiErr genai.APIError
	if errors.As(err, &apiErr) {
		return genai.APIError{
			Code:    apiErr.Code,
			Message: apiErr.Message,
			Status:  apiErr.Status,
			Details: apiErr.Details,
		}
	}
	return err
}

func (app *App) GenerateEmbeddingForNote(ctx context.Context, content, taskType string) ([]float32, error) {
	contents := []*genai.Content{
		genai.NewContentFromText(formatEmbeddingInput(content, taskType), genai.RoleUser),
	}
	result, err := app.Gemini.Models.EmbedContent(ctx,
		app.embeddingModel(),
		contents,
		&genai.EmbedContentConfig{
			OutputDimensionality: genai.Ptr[int32](EmbeddingDimensions),
		},
	)
	if err != nil {
		return nil, normalizeGenAIError(err)
	}
	if len(result.Embeddings) == 0 {
		return nil, fmt.Errorf("empty embeddings response received")
	}
	return result.Embeddings[0].Values, nil
}

func (app *App) GenerateMetadataForSimpleNote(ctx context.Context, content string) (map[string]string, error) {
	config := &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromText(string(utils.SimpleTextExtractionPrompt), genai.RoleUser),
		ResponseMIMEType:  "application/json",
		ResponseJsonSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"tldr": map[string]any{
					"type":        "string",
					"description": "Short summary (1 sentence) of the content.",
				},
				"tags": map[string]any{
					"type":        "string",
					"description": "Tags, topics, or keywords related to the text in string of array with [] format. Omit if none found.",
				},
			},
			"additionalProperties": false,
		},
	}

	result, err := app.Gemini.Models.GenerateContent(
		ctx,
		app.generationModel(),
		genai.Text(content),
		config,
	)
	if err != nil {
		return nil, normalizeGenAIError(err)
	}

	res := map[string]string{}
	err = json.Unmarshal([]byte(result.Text()), &res)
	if err != nil {
		return nil, fmt.Errorf("error unmarshaling simple note metadata: %w", err)
	}

	return res, nil
}

func (app *App) GenerateMetadataForWebNote(ctx context.Context, content string) (map[string]string, error) {
	config := &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromText(string(utils.WebExtractionPrompt), genai.RoleUser),
		ResponseMIMEType:  "application/json",
		ResponseJsonSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"image": map[string]any{
					"type":        "string",
					"description": "Primary image or Open Graph image for the page.",
				},
				"image_main": map[string]any{
					"type":        "string",
					"description": "true or omitted. Whether the image is the main focus of the page.",
				},
				"tldr": map[string]any{
					"type":        "string",
					"description": "Short summary (1 sentence) of the page or its content.",
				},
				"description": map[string]any{
					"type":        "string",
					"description": "Meta description or short contextual summary of the page.",
				},
				"tags": map[string]any{
					"type":        "string",
					"description": `Tags, topics, or keywords related to the page in string of array.`,
				},
			},
			"additionalProperties": false,
		},
	}

	result, err := app.Gemini.Models.GenerateContent(
		ctx,
		app.generationModel(),
		genai.Text(content),
		config,
	)
	if err != nil {
		return nil, normalizeGenAIError(err)
	}
	if result.Text() == "" {
		return nil, fmt.Errorf("empty response received from metadata generation")
	}

	res := map[string]string{}
	err = json.Unmarshal([]byte(result.Text()), &res)
	if err != nil {
		return nil, fmt.Errorf("error unmarshaling metadata: %w", err)
	}

	image, ok := res["image"]
	imageMain, imageMainOk := res["image_main"]
	if ok && imageMainOk && imageMain == "true" {
		imageMetadata, err := app.GenerateMetadataForImage(ctx, image)
		if err != nil {
			return nil, normalizeGenAIError(err)
		}
		for k, v := range imageMetadata {
			if k == "tags" {
				if existingTags, exists := res["tags"]; exists && existingTags != "" {
					var imageTags []string
					var webPageTags []string
					err := json.Unmarshal([]byte(v), &imageTags)
					if err != nil {
						return nil, fmt.Errorf("error unmarshaling image tags: %w", err)
					}
					err = json.Unmarshal([]byte(existingTags), &webPageTags)
					if err != nil {
						return nil, fmt.Errorf("error unmarshaling webpage tags: %w", err)
					}
					combinedTags := append(webPageTags, imageTags...)
					combinedTags = utils.UniqueStrings(combinedTags)
					combinedTagsJson, err := json.Marshal(combinedTags)
					if err != nil {
						return nil, fmt.Errorf("error marshaling combined tags: %w", err)
					}
					res["tags"] = string(combinedTagsJson)
					continue
				}
			}
			res[k] = v
		}
	}

	return res, nil
}

func (app *App) GenerateMetadataForImage(ctx context.Context, imageUrl string) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageUrl, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("error fetching image: unexpected status %s", resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	config := &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromText(string(utils.ImageExtractionPrompt), genai.RoleUser),
		ResponseMIMEType:  "application/json",
		ResponseJsonSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"tldr": map[string]any{
					"type":        "string",
					"description": "Short summary (1 sentence) of the image.",
				},
				"tags": map[string]any{
					"type":        "string",
					"description": `Tags, topics, or keywords related to the image in string of array.`,
				},
			},
			"additionalProperties": false,
		},
	}
	parts := []*genai.Part{
		{InlineData: &genai.Blob{Data: data, MIMEType: "image/jpeg"}},
	}
	contents := []*genai.Content{{Parts: parts}}
	result, err := app.Gemini.Models.GenerateContent(ctx, app.generationModel(), contents, config)
	if err != nil {
		return nil, normalizeGenAIError(err)
	}
	res := map[string]string{}
	err = json.Unmarshal([]byte(result.Text()), &res)
	if err != nil {
		return nil, fmt.Errorf("error unmarshaling image metadata: %w", err)
	}

	return res, nil
}
