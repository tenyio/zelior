package httpapi

import (
	"context"
	"io/fs"
	"log/slog"

	"github.com/gin-gonic/gin"

	"zelior/internal/auth"
	"zelior/internal/monitor"
	"zelior/internal/openplatform"
	"zelior/internal/system"
)

//go:generate go tool swag init -g swagger.go -d .,../auth,../system,../monitor,../openplatform --parseInternal --parseFuncBody -o ../../docs/swagger --outputTypes go

// Services holds the application services used by the HTTP routes.
type Services struct {
	Auth          *auth.Service
	LoginLimiter  auth.LoginLimiter
	APILimiter    auth.APILimiter
	Users         system.Users
	Roles         system.Roles
	Menus         system.Menus
	Parameters    system.Parameters
	Dictionaries  system.Dictionaries
	OperationLogs system.OperationLogs
	LoginLogs     system.LoginLogs
	Jobs          system.Jobs
	Monitor       monitor.Monitor
	OpenRegistry  openplatform.Registry
	OpenProvider  *openplatform.Provider
}

type RouterOptions struct {
	PublicOrigin   string
	TrustedProxies []string
	CheckReady     func(context.Context) error
	SwaggerEnabled bool
	Frontend       fs.FS
}

// NewRouter configures the HTTP engine and registers the API routes.
func NewRouter(log *slog.Logger, options RouterOptions, services Services) (*gin.Engine, error) {
	router := newEngine(log, options.CheckReady)
	if err := router.SetTrustedProxies(options.TrustedProxies); err != nil {
		return nil, err
	}
	router.Use(limitAPI(services.APILimiter))

	origin := options.PublicOrigin
	RegisterAuth(router, services.Auth, services.LoginLimiter, services.Parameters, services.Users, origin)
	registerEmail(router, services, origin)
	RegisterUsers(router, services.Auth, services.Users, origin)
	RegisterRoles(router, services.Auth, services.Roles, origin)
	RegisterParameters(router, services.Auth, services.Parameters, origin)
	RegisterDictionaries(router, services.Auth, services.Dictionaries, origin)
	RegisterMenus(router, services.Auth, services.Menus, origin)
	RegisterOperationLogs(router, services.Auth, services.OperationLogs)
	RegisterLoginLogs(router, services.Auth, services.LoginLogs)
	RegisterJobs(router, services.Auth, services.Jobs, origin, log)
	RegisterMonitor(router, services.Auth, services.Monitor)
	registerOpenApplications(router, services.Auth, services.OpenRegistry, origin)
	if services.OpenProvider != nil {
		registerOpenProtocol(router, openProtocol{
			provider: services.OpenProvider, accounts: services.Auth, loginLimiter: services.LoginLimiter,
			apiLimiter: services.APILimiter,
		})
	}
	if options.SwaggerEnabled {
		registerSwagger(router)
	}
	if options.Frontend != nil {
		if err := registerFrontend(router, options.Frontend); err != nil {
			return nil, err
		}
	}
	return router, nil
}
