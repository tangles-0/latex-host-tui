package api

import "time"

type DeviceCodeResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
	Interval     int    `json:"interval"`
}

type ThreadSummary struct {
	SenderHash    string    `json:"senderHash"`
	LastMessageAt time.Time `json:"lastMessageAt"`
	UnreadCount   int       `json:"unreadCount"`
	MessageCount  int       `json:"messageCount"`
	IsMuted       bool      `json:"isMuted"`
}

type ThreadsResponse struct {
	HasClaimedKey bool            `json:"hasClaimedKey"`
	Threads       []ThreadSummary `json:"threads"`
}

type MessageSummary struct {
	ID         string     `json:"id"`
	SenderHash string     `json:"senderHash"`
	Size       int        `json:"size"`
	CreatedAt  time.Time  `json:"createdAt"`
	ReadAt     *time.Time `json:"readAt"`
}

type ThreadMessagesResponse struct {
	HasClaimedKey bool             `json:"hasClaimedKey"`
	IsMuted       bool             `json:"isMuted"`
	Messages      []MessageSummary `json:"messages"`
}

type MessageDetail struct {
	ID         string     `json:"id"`
	SenderHash string     `json:"senderHash"`
	Size       int        `json:"size"`
	CreatedAt  time.Time  `json:"createdAt"`
	ReadAt     *time.Time `json:"readAt"`
	Ciphertext string     `json:"ciphertext"`
}

type MessageDetailResponse struct {
	Message MessageDetail `json:"message"`
}

type SendMessageRequest struct {
	RecipientFingerprint string `json:"recipientFingerprint"`
	Ciphertext           string `json:"ciphertext"`
}

type SendMessageResponse struct {
	Message struct {
		ID string `json:"id"`
	} `json:"message"`
}

type MuteRequest struct {
	SenderHash string `json:"senderHash"`
	Muted      bool   `json:"muted"`
}

type MuteResponse struct {
	OK         bool   `json:"ok"`
	SenderHash string `json:"senderHash"`
	IsMuted    bool   `json:"isMuted"`
}

type PublicKeyResponse struct {
	Fingerprint      string `json:"fingerprint"`
	PublicKeyArmored string `json:"publicKeyArmored"`
}

type PgpKeyStatus struct {
	ID                        string     `json:"id"`
	Fingerprint               string     `json:"fingerprint"`
	Status                    string     `json:"status"`
	VerifyChallengeCiphertext *string    `json:"verifyChallengeCiphertext"`
	VerifyExpiresAt           *time.Time `json:"verifyExpiresAt"`
	HasUserIdsWarn            bool       `json:"hasUserIdsWarning"`
	UpdatedAt                 time.Time  `json:"updatedAt"`
}

type AccountPgpKeyResponse struct {
	Key *PgpKeyStatus `json:"key"`
}

type PutPgpKeyRequest struct {
	PublicKeyArmored string `json:"publicKeyArmored"`
}

type VerifyPgpKeyRequest struct {
	Code string `json:"code"`
}

type APIError struct {
	Status   int
	Message  string
	Interval int
	// AuthFailed means local tokens were cleared; UI should return to login.
	AuthFailed bool
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "api error"
}

func (e *APIError) IsAuthFailed() bool {
	return e != nil && e.AuthFailed
}
