package contracts

// AIModelsRequest always describes an explicit draft. Never fill in a stored key.
type AIModelsRequest struct {
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey,omitempty"`
}

type AIModelsResponse struct {
	Models    []string `json:"models,omitempty"`
	ErrorCode string   `json:"errorCode,omitempty"`
}
