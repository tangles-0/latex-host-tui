package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type TokenProvider interface {
	AccessToken() string
	OnTokens(access, refresh string, expiresIn int, scope string) error
	RefreshToken() string
	ClearAuth() error
}

type Client struct {
	BaseURL    string
	HTTP       *http.Client
	Tokens     TokenProvider
	mu         sync.Mutex
	refreshing bool
}

func New(baseURL string, tokens TokenProvider) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP: &http.Client{
			Timeout: 30 * time.Second,
		},
		Tokens: tokens,
	}
}

func (c *Client) SetBaseURL(baseURL string) {
	c.BaseURL = strings.TrimRight(baseURL, "/")
}

func (c *Client) StartDeviceCode(ctx context.Context, deviceName string) (*DeviceCodeResponse, error) {
	body := map[string]string{}
	if deviceName != "" {
		body["device_name"] = deviceName
	}
	var out DeviceCodeResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/device/code", body, false, true, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) PollDevice(ctx context.Context, deviceCode string) (*TokenResponse, error) {
	body := map[string]string{"device_code": deviceCode}
	var out TokenResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/device/poll", body, false, true, &out); err != nil {
		return nil, err
	}
	if out.Error != "" {
		return &out, &APIError{Status: 400, Message: out.Error, Interval: out.Interval}
	}
	return &out, nil
}

func (c *Client) Refresh(ctx context.Context) (*TokenResponse, error) {
	if c.Tokens == nil || c.Tokens.RefreshToken() == "" {
		return nil, &APIError{Status: 401, Message: "No refresh token. Please log in again.", AuthFailed: true}
	}
	body := map[string]string{
		"grant_type":    "refresh_token",
		"refresh_token": c.Tokens.RefreshToken(),
	}
	var out TokenResponse
	// allowRefresh=false: this endpoint is the refresh itself.
	if err := c.doJSON(ctx, http.MethodPost, "/api/device/token", body, false, false, &out); err != nil {
		if isInvalidTokenError(err) {
			_ = c.clearAuth()
			return nil, &APIError{Status: 401, Message: "Session expired or revoked. Please log in again.", AuthFailed: true}
		}
		return nil, err
	}
	if out.AccessToken == "" {
		_ = c.clearAuth()
		return nil, &APIError{Status: 401, Message: "Invalid or expired refresh token.", AuthFailed: true}
	}
	if err := c.Tokens.OnTokens(out.AccessToken, out.RefreshToken, out.ExpiresIn, out.Scope); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) ListThreads(ctx context.Context) (*ThreadsResponse, error) {
	var out ThreadsResponse
	if err := c.doJSON(ctx, http.MethodGet, "/api/messages", nil, true, true, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) ListThreadMessages(ctx context.Context, senderHash string) (*ThreadMessagesResponse, error) {
	var out ThreadMessagesResponse
	path := "/api/messages/threads/" + senderHash
	if err := c.doJSON(ctx, http.MethodGet, path, nil, true, true, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetMessage(ctx context.Context, id string) (*MessageDetail, error) {
	var out MessageDetailResponse
	if err := c.doJSON(ctx, http.MethodGet, "/api/messages/"+id, nil, true, true, &out); err != nil {
		return nil, err
	}
	return &out.Message, nil
}

func (c *Client) SendMessage(ctx context.Context, recipientFingerprint, ciphertext string) (string, error) {
	body := SendMessageRequest{
		RecipientFingerprint: recipientFingerprint,
		Ciphertext:           ciphertext,
	}
	var out SendMessageResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/messages", body, true, true, &out); err != nil {
		return "", err
	}
	return out.Message.ID, nil
}

func (c *Client) Mute(ctx context.Context, senderHash string, muted bool) (*MuteResponse, error) {
	body := MuteRequest{SenderHash: senderHash, Muted: muted}
	var out MuteResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/messages/mute", body, true, true, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) ReplyKey(ctx context.Context, senderHash string) (*PublicKeyResponse, error) {
	var out PublicKeyResponse
	path := "/api/messages/threads/" + senderHash + "/reply-key"
	if err := c.doJSON(ctx, http.MethodGet, path, nil, true, true, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) LookupKey(ctx context.Context, fingerprint string) (*PublicKeyResponse, error) {
	var out PublicKeyResponse
	path := "/api/pgp/keys/" + fingerprint
	if err := c.doJSON(ctx, http.MethodGet, path, nil, true, true, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) AccountPgpKey(ctx context.Context) (*AccountPgpKeyResponse, error) {
	var out AccountPgpKeyResponse
	if err := c.doJSON(ctx, http.MethodGet, "/api/account/pgp-key", nil, true, true, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) PutPgpKey(ctx context.Context, publicKeyArmored string) (*AccountPgpKeyResponse, error) {
	body := PutPgpKeyRequest{PublicKeyArmored: publicKeyArmored}
	var out AccountPgpKeyResponse
	if err := c.doJSON(ctx, http.MethodPut, "/api/account/pgp-key", body, true, true, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) VerifyPgpKey(ctx context.Context, code string) (*AccountPgpKeyResponse, error) {
	body := VerifyPgpKeyRequest{Code: code}
	var out AccountPgpKeyResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/account/pgp-key/verify", body, true, true, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, auth, allowRefresh bool, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth && c.Tokens != nil {
		if tok := c.Tokens.AccessToken(); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("network: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}

	if allowRefresh && auth && resp.StatusCode == http.StatusUnauthorized && c.Tokens != nil && c.Tokens.RefreshToken() != "" {
		if err := c.refreshOnce(ctx); err == nil {
			return c.doJSON(ctx, method, path, body, auth, false, out)
		}
		// Refresh failed (revoked/expired) — tokens cleared by Refresh.
		return &APIError{
			Status:     http.StatusUnauthorized,
			Message:    "Session expired or revoked. Please log in again.",
			AuthFailed: true,
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errBody struct {
			Error    string `json:"error"`
			Interval int    `json:"interval"`
		}
		_ = json.Unmarshal(data, &errBody)
		msg := errBody.Error
		if msg == "" {
			msg = strings.TrimSpace(string(data))
			if msg == "" {
				msg = resp.Status
			}
		}
		apiErr := &APIError{Status: resp.StatusCode, Message: msg, Interval: errBody.Interval}
		if auth && resp.StatusCode == http.StatusUnauthorized {
			_ = c.clearAuth()
			apiErr.AuthFailed = true
			apiErr.Message = "Session expired or revoked. Please log in again."
		}
		return apiErr
	}

	if out == nil || len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func (c *Client) refreshOnce(ctx context.Context) error {
	deadline := time.Now().Add(5 * time.Second)
	for {
		c.mu.Lock()
		if !c.refreshing {
			c.refreshing = true
			c.mu.Unlock()
			break
		}
		c.mu.Unlock()
		if time.Now().After(deadline) {
			return &APIError{Status: 401, Message: "Token refresh busy; try again.", AuthFailed: false}
		}
		time.Sleep(50 * time.Millisecond)
	}
	defer func() {
		c.mu.Lock()
		c.refreshing = false
		c.mu.Unlock()
	}()
	_, err := c.Refresh(ctx)
	return err
}

func (c *Client) clearAuth() error {
	if c.Tokens == nil {
		return nil
	}
	return c.Tokens.ClearAuth()
}

func isInvalidTokenError(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	if apiErr.Status == http.StatusUnauthorized {
		return true
	}
	// /api/device/token returns 400 for revoked/invalid refresh tokens.
	if apiErr.Status == http.StatusBadRequest {
		msg := strings.ToLower(apiErr.Message)
		return strings.Contains(msg, "invalid") ||
			strings.Contains(msg, "expired") ||
			strings.Contains(msg, "revoked") ||
			strings.Contains(msg, "refresh_token")
	}
	return false
}
