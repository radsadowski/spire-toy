package authz

import (
	"context"
	"slices"

	"github.com/spiffe/go-spiffe/v2/spiffegrpc/grpccredentials"
	"github.com/spiffe/go-spiffe/v2/spiffeid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Policy maps a gRPC FullMethod to the SPIFFE IDs allowed to call it.
type Policy map[string][]spiffeid.ID

const healthCheck = "/grpc.health.v1.Health/Check"

func (p Policy) check(ctx context.Context, method string) error {
	if method == healthCheck {
		return nil
	}
	id, ok := grpccredentials.PeerIDFromContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "no SPIFFE identity")
	}
	if !slices.Contains(p[method], id) {
		return status.Errorf(codes.PermissionDenied, "%s may not call %s", id, method)
	}
	return nil
}

func Unary(p Policy) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		err := p.check(ctx, info.FullMethod)
		if err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

func Stream(p Policy) grpc.StreamServerInterceptor { /* same, with ss.Context() */
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		err := p.check(ss.Context(), info.FullMethod)
		if err != nil {
			return err
		}
		return handler(srv, ss)
	}
}
