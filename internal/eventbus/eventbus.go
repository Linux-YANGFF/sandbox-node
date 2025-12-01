package eventbus

import (
	"sync"
)

// EventType 定义事件类型
type EventType string

const (
	EventSandboxCreated EventType = "sandbox.created"
	EventDataReady      EventType = "data.ready"
	EventTaskCompleted  EventType = "task.completed"
)

// Event 定义事件结构
type Event struct {
	Type    EventType
	Payload interface{}
}

// EventHandler 事件处理器接口
type EventHandler func(event Event) error

// EventBus 事件总线接口
type EventBus interface {
	Subscribe(eventType EventType, handler EventHandler)
	Publish(event Event)
}

// eventBus 实现
type eventBus struct {
	handlers map[EventType][]EventHandler
	mu       sync.RWMutex
}

// NewEventBus 创建事件总线
func NewEventBus() EventBus {
	return &eventBus{
		handlers: make(map[EventType][]EventHandler),
	}
}

// Subscribe 订阅事件
func (b *eventBus) Subscribe(eventType EventType, handler EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[eventType] = append(b.handlers[eventType], handler)
}

// Publish 发布事件
func (b *eventBus) Publish(event Event) {
	b.mu.RLock()
	handlers := b.handlers[event.Type]
	b.mu.RUnlock()

	for _, handler := range handlers {
		go func(h EventHandler) {
			// TODO: 错误处理和日志记录
			_ = h(event)
		}(handler)
	}
}
