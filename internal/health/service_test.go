package health

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	healthv1 "github.com/aranw/example-project-structure/pkg/gen/api/health/v1"
)

func TestCheckReturnsServing(t *testing.T) {
	svc := NewService()
	resp, err := svc.Check(context.Background(), connect.NewRequest(&healthv1.CheckRequest{}))
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if got := resp.Msg.GetStatus(); got != healthv1.CheckResponse_STATUS_SERVING {
		t.Errorf("status: got %s, want STATUS_SERVING", got)
	}
}
