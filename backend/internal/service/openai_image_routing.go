package service

import (
	"context"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/tidwall/gjson"
)

type openAIImageRequestModelContextKey struct{}

// Keep the hosted image model separate from the outer Responses text model.
func WithOpenAIImageGenerationRequest(ctx context.Context, requestedModel string, body []byte) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	intent := IsExplicitImageGenerationIntent(openAIResponsesEndpoint, requestedModel, body)
	ctx = context.WithValue(ctx, ctxkey.OpenAIImageGenerationIntent, intent)
	model := ""
	if intent {
		model = "gpt-image-2"
		if isOpenAIImageGenerationModel(requestedModel) {
			model = strings.TrimSpace(requestedModel)
		} else if bodyModel := gjson.GetBytes(body, "model").String(); isOpenAIImageGenerationModel(bodyModel) {
			model = strings.TrimSpace(bodyModel)
		} else {
			gjson.GetBytes(body, "tools").ForEach(func(_, tool gjson.Result) bool {
				if openAIJSONString(tool.Get("type")) != "image_generation" {
					return true
				}
				if explicit := openAIJSONString(tool.Get("model")); explicit != "" {
					model = explicit
				}
				return false
			})
		}
	}
	return context.WithValue(ctx, openAIImageRequestModelContextKey{}, model)
}

func openAIImageRequestModel(ctx context.Context, requestedModel string) string {
	if ctx != nil {
		if model, _ := ctx.Value(openAIImageRequestModelContextKey{}).(string); model != "" {
			return model
		}
	}
	if isOpenAIImageGenerationModel(requestedModel) || OpenAIImagesEndpointFromContext(ctx) {
		return strings.TrimSpace(requestedModel)
	}
	if OpenAIImageGenerationIntentFromContext(ctx) {
		return "gpt-image-2"
	}
	return ""
}

func openAIImageRequestRejection(ctx context.Context, account *Account, requestedModel string) string {
	if account == nil || !account.IsOpenAI() {
		return ""
	}
	model := openAIImageRequestModel(ctx, requestedModel)
	if model == "" {
		return ""
	}
	if !account.IsModelSupported(model) {
		return "image_model_not_supported"
	}
	if account.isModelRateLimitedWithContext(WithOpenAIImageGenerationIntent(ctx), model) {
		return "image_model_rate_limited"
	}
	return ""
}
