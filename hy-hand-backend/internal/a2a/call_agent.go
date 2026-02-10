package a2a

import (
	"context"
	"fmt"

	"github.com/hy-hand/backend/pkg/logger"
)

// CallAgent sends a message to a remote agent via A2A.
// agentURL should point to the agent's A2A endpoint (e.g. http://host/agents/{id}/a2a).
func CallAgent(ctx context.Context, agentURL, message string, log logger.Logger) (string, error) {
	if agentURL == "" {
		return "", fmt.Errorf("agent URL is empty")
	}

	client, err := NewA2AClient(ctx, agentURL, log)
	if err != nil {
		return "", err
	}
	defer client.Close()

	return client.SendMessage(ctx, message)
}
