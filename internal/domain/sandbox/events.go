// Package sandbox 沙箱领域模型
package sandbox

import "time"

// EventType 沙箱事件类型
type EventType string

const (
	// EventCreated 沙箱创建事件
	EventCreated EventType = "sandbox.created"
	// EventStarted 沙箱启动事件
	EventStarted EventType = "sandbox.started"
	// EventRunning 沙箱运行中事件
	EventRunning EventType = "sandbox.running"
	// EventCompleted 沙箱完成事件
	EventCompleted EventType = "sandbox.completed"
	// EventFailed 沙箱失败事件
	EventFailed EventType = "sandbox.failed"
	// EventStopped 沙箱停止事件
	EventStopped EventType = "sandbox.stopped"
	// EventDeleted 沙箱删除事件
	EventDeleted EventType = "sandbox.deleted"
	// EventDataReady 数据就绪事件
	EventDataReady EventType = "sandbox.data_ready"
)

// Event 沙箱领域事件
type Event struct {
	Type      EventType `json:"type"`
	Sandbox   *Sandbox  `json:"sandbox"`
	Timestamp time.Time `json:"timestamp"`
	Metadata  EventMeta `json:"metadata,omitempty"`
}

// EventMeta 事件元数据
type EventMeta struct {
	ExitCode int    `json:"exit_code,omitempty"`
	Error    string `json:"error,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// NewEvent 创建沙箱事件
func NewEvent(eventType EventType, sandbox *Sandbox) Event {
	return Event{
		Type:      eventType,
		Sandbox:   sandbox,
		Timestamp: time.Now(),
	}
}

// NewEventWithMeta 创建带元数据的沙箱事件
func NewEventWithMeta(eventType EventType, sandbox *Sandbox, meta EventMeta) Event {
	return Event{
		Type:      eventType,
		Sandbox:   sandbox,
		Timestamp: time.Now(),
		Metadata:  meta,
	}
}

// CreatedEvent 创建沙箱创建事件
func CreatedEvent(sandbox *Sandbox) Event {
	return NewEvent(EventCreated, sandbox)
}

// RunningEvent 创建沙箱运行事件
func RunningEvent(sandbox *Sandbox) Event {
	return NewEvent(EventRunning, sandbox)
}

// CompletedEvent 创建沙箱完成事件
func CompletedEvent(sandbox *Sandbox, exitCode int) Event {
	return NewEventWithMeta(EventCompleted, sandbox, EventMeta{ExitCode: exitCode})
}

// FailedEvent 创建沙箱失败事件
func FailedEvent(sandbox *Sandbox, exitCode int, errMsg string) Event {
	return NewEventWithMeta(EventFailed, sandbox, EventMeta{
		ExitCode: exitCode,
		Error:    errMsg,
	})
}

// DeletedEvent 创建沙箱删除事件
func DeletedEvent(sandbox *Sandbox, reason string) Event {
	return NewEventWithMeta(EventDeleted, sandbox, EventMeta{Reason: reason})
}
