package trakt

// NewClientWithURL vise un autre serveur que Trakt (tests)
func NewClientWithURL(clientID, baseURL string) *Client {
	client := NewClient(clientID)
	client.baseURL = baseURL
	return client
}
