package ui

import (
	"github.com/latex-gg/latex-host-tui/internal/api"
)

type errMsg struct{ err error }

func (e errMsg) Error() string { return e.err.Error() }

type statusMsg string

type loginStartedMsg struct {
	code *api.DeviceCodeResponse
}

type loginApprovedMsg struct {
	tokens *api.TokenResponse
}

type loginPendingMsg struct {
	interval int
}

type threadsLoadedMsg struct {
	resp *api.ThreadsResponse
}

type threadLoadedMsg struct {
	senderHash string
	resp       *api.ThreadMessagesResponse
}

type messageLoadedMsg struct {
	detail    *api.MessageDetail
	plaintext string
}

type accountLoadedMsg struct {
	key *api.PgpKeyStatus
}

type keyUnlockedMsg struct{}

type muteDoneMsg struct {
	senderHash string
	muted      bool
}

type sendDoneMsg struct {
	id string
}

type replyKeyLoadedMsg struct {
	key *api.PublicKeyResponse
}

type navigateMsg struct {
	screen Screen
}

type pgpClaimProgressMsg string

type pgpVerifiedMsg struct {
	key     *api.PgpKeyStatus
	already bool
}

type decryptDoneMsg struct {
	plaintext string
}

type Screen int

const (
	ScreenBoot Screen = iota
	ScreenSplash
	ScreenLogin
	ScreenUnlock
	ScreenInbox
	ScreenThread
	ScreenMessage
	ScreenCompose
	ScreenSettings
	ScreenDecrypt
)
