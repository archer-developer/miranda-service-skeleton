package mcpserver

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew_ReturnsServer(t *testing.T) {
	server := New(nil)
	assert.NotNil(t, server)
}

func TestPingHandler_RejectsEmptyMessage(t *testing.T) {
	handler := pingHandler(slog.Default())

	_, _, err := handler(context.Background(), nil, PingInput{Message: "   "})
	assert.Error(t, err)
}

func TestPingHandler_EchoesMessage(t *testing.T) {
	handler := pingHandler(slog.Default())

	result, out, err := handler(context.Background(), nil, PingInput{Message: "hello"})
	require.NoError(t, err)
	assert.Equal(t, "hello", out.Message)
	assert.NotEmpty(t, out.Time)
	require.Len(t, result.Content, 1)
}
