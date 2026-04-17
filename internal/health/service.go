package health

import (
	"context"

	"connectrpc.com/connect"

	healthv1 "github.com/aranw/example-project-structure/pkg/gen/api/health/v1"
	"github.com/aranw/example-project-structure/pkg/gen/api/health/v1/healthv1connect"
)

type Service struct {
	healthv1connect.UnimplementedHealthServiceHandler
}

func NewService() *Service { return &Service{} }

func (s *Service) Check(_ context.Context, _ *connect.Request[healthv1.CheckRequest]) (*connect.Response[healthv1.CheckResponse], error) {
	return connect.NewResponse(&healthv1.CheckResponse{
		Status: healthv1.CheckResponse_STATUS_SERVING,
	}), nil
}
