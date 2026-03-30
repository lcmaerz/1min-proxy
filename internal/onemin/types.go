package onemin

import "encoding/json"

type FeatureRequest struct {
	Type           string       `json:"type"`
	Model          string       `json:"model,omitempty"`
	ConversationID string       `json:"conversationId,omitempty"`
	PromptObject   PromptObject `json:"promptObject"`
}

type ChatRequest struct {
	Type         string           `json:"type"`
	Model        string           `json:"model,omitempty"`
	PromptObject ChatPromptObject `json:"promptObject"`
}

type ChatPromptObject struct {
	Prompt         string           `json:"prompt,omitempty"`
	ConversationID string           `json:"conversationId,omitempty"`
	Settings       *ChatSettings    `json:"settings,omitempty"`
	Attachments    *ChatAttachments `json:"attachments,omitempty"`
	Temperature    *float64         `json:"temperature,omitempty"`
	TopP           *float64         `json:"top_p,omitempty"`
	MaxTokens      *int             `json:"max_tokens,omitempty"`
}

type ChatSettings struct {
	WebSearchSettings ChatWebSearchSettings `json:"webSearchSettings"`
	HistorySettings   ChatHistorySettings   `json:"historySettings"`
	WithMemories      bool                  `json:"withMemories"`
}

type ChatWebSearchSettings struct {
	WebSearch bool `json:"webSearch"`
	NumOfSite int  `json:"numOfSite,omitempty"`
	MaxWord   int  `json:"maxWord,omitempty"`
}

type ChatHistorySettings struct {
	IsMixed             bool `json:"isMixed"`
	HistoryMessageLimit int  `json:"historyMessageLimit,omitempty"`
}

type ChatAttachments struct {
	Images []string `json:"images,omitempty"`
	Files  []string `json:"files,omitempty"`
}

type PromptObject struct {
	Prompt       string   `json:"prompt,omitempty"`
	IsMixed      bool     `json:"isMixed"`
	WebSearch    bool     `json:"webSearch"`
	ImageList    []string `json:"imageList,omitempty"`
	ImageURL     string   `json:"imageUrl,omitempty"`
	N            int      `json:"n,omitempty"`
	AspectWidth  int      `json:"aspect_width,omitempty"`
	AspectHeight int      `json:"aspect_height,omitempty"`
	Text         string   `json:"text,omitempty"`
	Voice        string   `json:"voice,omitempty"`
	ResponseFmt  string   `json:"response_format,omitempty"`
	Speed        *float64 `json:"speed,omitempty"`
	AudioURL     string   `json:"audioUrl,omitempty"`
	Temperature  *float64 `json:"temperature,omitempty"`
	TopP         *float64 `json:"top_p,omitempty"`
	MaxTokens    *int     `json:"maxTokens,omitempty"`
}

type FeatureResponse struct {
	AIRecord AIRecord `json:"aiRecord"`
}

type AIRecord struct {
	UUID           string         `json:"uuid"`
	Model          string         `json:"model"`
	Type           string         `json:"type"`
	Status         string         `json:"status"`
	TemporaryURL   string         `json:"temporaryUrl"`
	AIRecordDetail AIRecordDetail `json:"aiRecordDetail"`
}

type AIRecordDetail struct {
	PromptObject json.RawMessage `json:"promptObject"`
	ResultObject any             `json:"resultObject"`
}

type AssetUploadResponse struct {
	Asset       json.RawMessage `json:"asset"`
	FileContent FileContent     `json:"fileContent"`
}

type FileContent struct {
	UUID   string `json:"uuid"`
	Path   string `json:"path"`
	Type   string `json:"type"`
	Status string `json:"status"`
}

type UpstreamError struct {
	Success bool `json:"success"`
	Error   struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type ModelsListResponse struct {
	Models []ModelEntry `json:"models"`
	Total  int          `json:"total"`
}

type ModelEntry struct {
	UUID           string              `json:"uuid"`
	ModelID        string              `json:"modelId"`
	Name           string              `json:"name"`
	Group          string              `json:"group"`
	Provider       string              `json:"provider"`
	Status         string              `json:"status"`
	Features       []string            `json:"features"`
	// CreditMetadata varies by model/feature (numbers, strings, or nested objects upstream).
	CreditMetadata json.RawMessage `json:"creditMetadata"`
	Modality       map[string][]string `json:"modality"`
}
