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

// GetTraceContext 获取 Trace 上下文
func GetTraceContext(ctx context.Context) *TraceContext {
	if traceCtx, ok := ctx.Value(traceContextKey).(*TraceContext); ok {
		return traceCtx
	}
	// 如果没有找到，创建一个新的
	_, traceCtx := NewTraceContext(ctx)
	return traceCtx
}
