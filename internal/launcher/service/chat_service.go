package service

import (
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/dashboard"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

// ChatService exposes authenticated dashboard chat operations to the frontend.
type ChatService struct {
	process *process.ProcessManager
}

// NewChatService creates the dashboard chat service.
func NewChatService(manager *process.ProcessManager) *ChatService {
	return &ChatService{process: manager}
}

// GetWebuiSession resolves a dashboard session for the embedded WebUI tab.
func (s *ChatService) GetWebuiSession(instanceID string) (dashboard.WebuiSession, error) {
	return dashboard.GetWebuiSession(s.process, instanceID)
}

// DashboardApiRequest proxies an allow-listed authenticated dashboard request.
func (s *ChatService) DashboardApiRequest(instanceID, method, path string, body any) (any, error) {
	return dashboard.DashboardApiRequest(s.process, instanceID, method, path, body)
}

// ChatFetchMedia returns one chat media file as base64.
func (s *ChatService) ChatFetchMedia(instanceID, path string) (dashboard.ChatMediaPayload, error) {
	return dashboard.ChatFetchMedia(s.process, instanceID, path)
}

// ChatUploadFile uploads one chat attachment.
func (s *ChatService) ChatUploadFile(instanceID, filename, contentType, base64Data string) (dashboard.ChatUploadedFile, error) {
	return dashboard.ChatUploadFile(s.process, instanceID, filename, contentType, base64Data)
}

// ChatSendMessage sends a chat message and streams events on a per-request
// Wails event name.
func (s *ChatService) ChatSendMessage(instanceID string, sessionID *string, message any, provider, model *string, enableStreaming, enableReasoning, skipUserHistory *bool, turnID, locale, mode, targetMessageID *string, requestID string) error {
	emit := func(event dashboard.ChatStreamEvent) {
		events.Emit("chat-stream:"+requestID, event)
	}
	return dashboard.ChatSendMessage(s.process, instanceID, sessionID, message, provider, model, enableStreaming, enableReasoning, skipUserHistory, turnID, locale, mode, targetMessageID, emit)
}

// ChatResumeRun reconnects to an active chat run stream.
func (s *ChatService) ChatResumeRun(instanceID, runID, requestID string) error {
	emit := func(event dashboard.ChatStreamEvent) {
		events.Emit("chat-stream:"+requestID, event)
	}
	return dashboard.ChatResumeRun(s.process, instanceID, runID, emit)
}
