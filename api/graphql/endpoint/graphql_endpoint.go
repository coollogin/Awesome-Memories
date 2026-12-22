package graphql_endpoint

import (
	"context"
	"net/http"
	"sync"
	"time"

	graphql "github.com/99designs/gqlgen/graphql"
	graphql_handler "github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/lru"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	photoview_graphql "github.com/photoview/photoview/api/graphql"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/resolvers"
	"github.com/photoview/photoview/api/loginlimit"
	"github.com/photoview/photoview/api/maintenance"
	"github.com/photoview/photoview/api/server"
	"github.com/photoview/photoview/api/utils"
	"github.com/vektah/gqlparser/v2/ast"
	"gorm.io/gorm"
)

const maintenanceGraphQLError = "service temporarily unavailable during database restore"

func GraphqlEndpoint(db *gorm.DB, gate *maintenance.Gate) http.Handler {
	loginLimiter := loginlimit.NewLimiter(nil)
	graphqlResolver := resolvers.NewRootResolver(db, loginLimiter)
	graphqlDirective := photoview_graphql.DirectiveRoot{}
	graphqlDirective.IsAdmin = photoview_graphql.IsAdmin
	graphqlDirective.IsAuthorized = photoview_graphql.IsAuthorized

	graphqlConfig := photoview_graphql.Config{
		Resolvers:  &graphqlResolver,
		Directives: graphqlDirective,
	}

	graphqlServer := graphql_handler.New(photoview_graphql.NewExecutableSchema(graphqlConfig))
	if gate != nil {
		graphqlServer.AroundOperations(func(ctx context.Context, next graphql.OperationHandler) graphql.ResponseHandler {
			return maintenanceOperationMiddleware(ctx, gate, next)
		})
	}
	graphqlServer.AddTransport(transport.Websocket{
		KeepAlivePingInterval: 10 * time.Second,
		Implementation:        server.WebsocketImplementation(utils.DevelopmentMode()),
		InitFunc:              auth.AuthWebsocketInit(),
	})
	graphqlServer.AddTransport(transport.Options{})
	graphqlServer.AddTransport(transport.GET{})
	graphqlServer.AddTransport(transport.POST{})
	graphqlServer.AddTransport(transport.MultipartForm{})

	graphqlServer.SetQueryCache(lru.New[*ast.QueryDocument](1000))

	graphqlServer.Use(extension.AutomaticPersistedQuery{
		Cache: lru.New[string](100),
	})

	if utils.DevelopmentMode() {
		graphqlServer.Use(extension.Introspection{})
	}

	return loginlimit.Middleware(graphqlServer)
}

func maintenanceOperationMiddleware(ctx context.Context, gate *maintenance.Gate, next graphql.OperationHandler) graphql.ResponseHandler {
	opCtx := graphql.GetOperationContext(ctx)
	if opCtx != nil && opCtx.Operation != nil && opCtx.Operation.Operation == ast.Subscription {
		if gate.Active() {
			return graphql.OneShot(graphql.ErrorResponse(ctx, maintenanceGraphQLError))
		}
		return next(ctx)
	}
	if !gate.TryBeginOperation() {
		return graphql.OneShot(graphql.ErrorResponse(ctx, maintenanceGraphQLError))
	}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(gate.EndOperation) }
	context.AfterFunc(ctx, release)
	handler := next(ctx)
	return func(responseCtx context.Context) *graphql.Response {
		response := handler(responseCtx)
		if response == nil || response.HasNext == nil || !*response.HasNext {
			release()
		}
		return response
	}
}
