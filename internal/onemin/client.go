package onemin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strings"
)

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string, httpClient *http.Client) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    httpClient,
	}
}

func (c *Client) Features(ctx context.Context, apiKey string, request FeatureRequest, streaming bool) (FeatureResponse, int, []byte, error) {
	var response FeatureResponse

	uri, err := c.featureURL(streaming)
	if err != nil {
		return response, 0, nil, err
	}

	body, err := json.Marshal(request)
	if err != nil {
		return response, 0, nil, fmt.Errorf("marshal feature request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, uri, bytes.NewReader(body))
	if err != nil {
		return response, 0, nil, fmt.Errorf("create feature request: %w", err)
	}
	httpReq.Header.Set("API-KEY", apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return response, 0, nil, fmt.Errorf("do feature request: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return response, httpResp.StatusCode, nil, fmt.Errorf("read feature response: %w", err)
	}

	if httpResp.StatusCode >= 400 {
		return response, httpResp.StatusCode, respBody, nil
	}
	if err := json.Unmarshal(respBody, &response); err != nil {
		return response, httpResp.StatusCode, respBody, fmt.Errorf("decode feature response: %w", err)
	}
	return response, httpResp.StatusCode, respBody, nil
}

func (c *Client) FeaturesStream(ctx context.Context, apiKey string, request FeatureRequest) (*http.Response, error) {
	uri, err := c.featureURL(true)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("marshal stream request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, uri, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create stream request: %w", err)
	}
	httpReq.Header.Set("API-KEY", apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do stream request: %w", err)
	}
	return httpResp, nil
}

func (c *Client) ChatWithAI(ctx context.Context, apiKey string, request ChatRequest, streaming bool) (FeatureResponse, int, []byte, error) {
	var response FeatureResponse

	uri, err := c.chatWithAIURL(streaming)
	if err != nil {
		return response, 0, nil, err
	}

	body, err := json.Marshal(request)
	if err != nil {
		return response, 0, nil, fmt.Errorf("marshal chat request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, uri, bytes.NewReader(body))
	if err != nil {
		return response, 0, nil, fmt.Errorf("create chat request: %w", err)
	}
	httpReq.Header.Set("API-KEY", apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return response, 0, nil, fmt.Errorf("do chat request: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return response, httpResp.StatusCode, nil, fmt.Errorf("read chat response: %w", err)
	}
	if httpResp.StatusCode >= 400 {
		return response, httpResp.StatusCode, respBody, nil
	}
	if err := json.Unmarshal(respBody, &response); err != nil {
		return response, httpResp.StatusCode, respBody, fmt.Errorf("decode chat response: %w", err)
	}
	return response, httpResp.StatusCode, respBody, nil
}

func (c *Client) ChatWithAIStream(ctx context.Context, apiKey string, request ChatRequest) (*http.Response, error) {
	uri, err := c.chatWithAIURL(true)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("marshal stream request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, uri, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create stream request: %w", err)
	}
	httpReq.Header.Set("API-KEY", apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do stream request: %w", err)
	}
	return httpResp, nil
}

func (c *Client) CreateConversation(ctx context.Context, apiKey, model string) (string, int, []byte, error) {
	uri, err := c.conversationURL()
	if err != nil {
		return "", 0, nil, err
	}

	request := map[string]string{
		"type": "UNIFY_CHAT_WITH_AI",
	}
	if strings.TrimSpace(model) != "" {
		request["model"] = model
	}

	body, err := json.Marshal(request)
	if err != nil {
		return "", 0, nil, fmt.Errorf("marshal conversation request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, uri, bytes.NewReader(body))
	if err != nil {
		return "", 0, nil, fmt.Errorf("create conversation request: %w", err)
	}
	httpReq.Header.Set("API-KEY", apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return "", 0, nil, fmt.Errorf("do conversation request: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return "", httpResp.StatusCode, nil, fmt.Errorf("read conversation response: %w", err)
	}
	if httpResp.StatusCode >= 400 {
		return "", httpResp.StatusCode, respBody, nil
	}

	conversationID := conversationIDFromResponse(respBody)
	if conversationID == "" {
		return "", httpResp.StatusCode, respBody, fmt.Errorf("conversation response missing conversation id")
	}
	return conversationID, httpResp.StatusCode, respBody, nil
}

func (c *Client) UploadAsset(ctx context.Context, apiKey, filename, contentType string, fileBytes []byte) (AssetUploadResponse, int, []byte, error) {
	var response AssetUploadResponse
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	part, err := writer.CreateFormFile("asset", filename)
	if err != nil {
		return response, 0, nil, fmt.Errorf("create multipart file: %w", err)
	}
	if _, err := part.Write(fileBytes); err != nil {
		return response, 0, nil, fmt.Errorf("write multipart body: %w", err)
	}
	if err := writer.Close(); err != nil {
		return response, 0, nil, fmt.Errorf("close multipart writer: %w", err)
	}

	uri := c.baseURL + "/api/assets"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, uri, &body)
	if err != nil {
		return response, 0, nil, fmt.Errorf("create upload request: %w", err)
	}
	httpReq.Header.Set("API-KEY", apiKey)
	httpReq.Header.Set("Content-Type", writer.FormDataContentType())
	if contentType != "" {
		httpReq.Header.Set("X-Asset-Content-Type", contentType)
	}

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return response, 0, nil, fmt.Errorf("do upload request: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return response, httpResp.StatusCode, nil, fmt.Errorf("read upload response: %w", err)
	}
	if httpResp.StatusCode >= 400 {
		return response, httpResp.StatusCode, respBody, nil
	}
	if err := json.Unmarshal(respBody, &response); err != nil {
		return response, httpResp.StatusCode, respBody, fmt.Errorf("decode upload response: %w", err)
	}
	return response, httpResp.StatusCode, respBody, nil
}

func (c *Client) Result(ctx context.Context, apiKey, resultID string) (FeatureResponse, int, []byte, error) {
	var response FeatureResponse
	uri, err := c.resultURL(resultID)
	if err != nil {
		return response, 0, nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
	if err != nil {
		return response, 0, nil, fmt.Errorf("create result request: %w", err)
	}
	httpReq.Header.Set("API-KEY", apiKey)

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return response, 0, nil, fmt.Errorf("do result request: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return response, httpResp.StatusCode, nil, fmt.Errorf("read result response: %w", err)
	}
	if httpResp.StatusCode >= 400 {
		return response, httpResp.StatusCode, respBody, nil
	}
	if err := json.Unmarshal(respBody, &response); err != nil {
		return response, httpResp.StatusCode, respBody, fmt.Errorf("decode result response: %w", err)
	}
	return response, httpResp.StatusCode, respBody, nil
}

func (c *Client) OpenAIChat(ctx context.Context, apiKey string, body []byte) (int, []byte, error) {
	uri, err := c.openAICompatibleURL()
	if err != nil {
		return 0, nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, uri, bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("create openai-compatible request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return 0, nil, fmt.Errorf("do openai-compatible request: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return httpResp.StatusCode, nil, fmt.Errorf("read openai-compatible response: %w", err)
	}
	return httpResp.StatusCode, respBody, nil
}

func (c *Client) OpenAIChatStream(ctx context.Context, apiKey string, body []byte) (*http.Response, error) {
	uri, err := c.openAICompatibleURL()
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, uri, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create openai-compatible stream request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	return c.http.Do(httpReq)
}

func (c *Client) openAICompatibleURL() (string, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base url: %w", err)
	}
	u.Path = path.Join(u.Path, "/openai/v1/chat/completions")
	return u.String(), nil
}

func (c *Client) ListModels(ctx context.Context, feature string) (ModelsListResponse, error) {
	var response ModelsListResponse
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return response, fmt.Errorf("parse base url: %w", err)
	}
	u.Path = path.Join(u.Path, "/models")
	query := u.Query()
	query.Set("feature", feature)
	u.RawQuery = query.Encode()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return response, fmt.Errorf("create models request: %w", err)
	}

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return response, fmt.Errorf("do models request: %w", err)
	}
	defer httpResp.Body.Close()

	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return response, fmt.Errorf("read models response: %w", err)
	}
	if httpResp.StatusCode >= 400 {
		return response, fmt.Errorf("models endpoint returned %d", httpResp.StatusCode)
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return response, fmt.Errorf("decode models response: %w", err)
	}
	return response, nil
}

func (c *Client) featureURL(streaming bool) (string, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base url: %w", err)
	}
	u.Path = path.Join(u.Path, "/api/features")
	if streaming {
		query := u.Query()
		query.Set("isStreaming", "true")
		u.RawQuery = query.Encode()
	}
	return u.String(), nil
}

func (c *Client) chatWithAIURL(streaming bool) (string, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base url: %w", err)
	}
	u.Path = path.Join(u.Path, "/api/chat-with-ai")
	if streaming {
		query := u.Query()
		query.Set("isStreaming", "true")
		u.RawQuery = query.Encode()
	}
	return u.String(), nil
}

func (c *Client) conversationURL() (string, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base url: %w", err)
	}
	u.Path = path.Join(u.Path, "/api/conversations")
	return u.String(), nil
}

func (c *Client) resultURL(resultID string) (string, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base url: %w", err)
	}
	u.Path = path.Join(u.Path, "/api/results", resultID)
	return u.String(), nil
}

func conversationIDFromResponse(raw []byte) string {
	var asMap map[string]any
	if err := json.Unmarshal(raw, &asMap); err != nil {
		return ""
	}
	if id := nestedString(asMap, "conversationId"); id != "" {
		return id
	}
	if id := nestedString(asMap, "id"); id != "" {
		return id
	}
	if id := nestedString(asMap, "uuid"); id != "" {
		return id
	}
	if conversation, ok := asMap["conversation"].(map[string]any); ok {
		if id := nestedString(conversation, "conversationId"); id != "" {
			return id
		}
		if id := nestedString(conversation, "id"); id != "" {
			return id
		}
		if id := nestedString(conversation, "uuid"); id != "" {
			return id
		}
	}
	return ""
}

func nestedString(data map[string]any, key string) string {
	value, ok := data[key]
	if !ok {
		return ""
	}
	asString, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(asString)
}
