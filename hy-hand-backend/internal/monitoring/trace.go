package monitoring

import (
	"context"

	"github.com/google/uuid"
)

// TraceContext Trace 上下文
type TraceContext struct {
	TraceID      string
	SpanID       string
	ParentSpanID *string
}

type contextKey string

const traceContextKey contextKey = "trace"

// NewTraceContext 创建新的 Trace 上下文
func NewTraceContext(ctx context.Context) (context.Context, *TraceContext) {
	traceCtx := &TraceContext{
		TraceID: uuid.New().String(),
		SpanID:  uuid.New().String(),
	}
	return context.WithValue(ctx, traceContextKey, traceCtx), traceCtx
}

// CreateChildSpan 创建子 Span
func CreateChildSpan(ctx context.Context) (context.Context, *TraceContext) {
	parentTrace := GetTraceContext(ctx)
	if parentTrace == nil {
		return NewTraceContext(ctx)
	}

	childTrace := &TraceContext{
		TraceID:      parentTrace.TraceID,
		SpanID:       uuid.New().String(),
		ParentSpanID: &parentTrace.SpanID,
	}
	return context.WithValue(ctx, traceContextKey, childTrace), childTrace
}

// GetTraceContext 获取 Trace 上下文（如果不存在则创建新的）
func GetTraceContext(ctx context.Context) *TraceContext {
	if traceCtx, ok := ctx.Value(traceContextKey).(*TraceContext); ok {
		return traceCtx
	}
	// 如果没有找到，创建一个新的
	_, traceCtx := NewTraceContext(ctx)
	return traceCtx
}

// GetTraceContextIfExists 获取 Trace 上下文（如果不存在返回 nil，不创建新的）
func GetTraceContextIfExists(ctx context.Context) *TraceContext {
	if traceCtx, ok := ctx.Value(traceContextKey).(*TraceContext); ok {
		return traceCtx
	}
	return nil
}

// NewTraceContextWithIDs 使用指定的 TraceID 和 ParentSpanID 创建 Trace 上下文
// 用于跨 Agent 追踪：接收端使用发送端传来的 TraceID
func NewTraceContextWithIDs(ctx context.Context, traceID, parentSpanID string) (context.Context, *TraceContext) {
	traceCtx := &TraceContext{
		TraceID:      traceID,
		SpanID:       uuid.New().String(),
		ParentSpanID: &parentSpanID,
	}
	return context.WithValue(ctx, traceContextKey, traceCtx), traceCtx
}
