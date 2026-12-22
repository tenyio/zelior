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

//go:generate go tool swag init -g swagger.go -d .,../auth,../system,../settings,../monitor,../openplatform --parseInternal --parseFuncBody -o ../../docs/swagger --outputTypes go

// Services holds the application services used by the HTTP routes.
type Services struct {
	Auth         *auth.Service
	LoginLimiter auth.LoginLimiter
	APILimiter   auth.APILimiter
	Storage      system.ObjectStore
	Users        system.Users
	Roles        system.Roles

	Settings      system.SettingsService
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
	if services.Users.Stats.Redis != nil {
		router.Use(func(c *gin.Context) {
			if c.Request.Method != "GET" {
				c.Set(statsBackendKey, services.Users.Stats)
			}
			c.Next()
		})
	}

	origin := options.PublicOrigin
	services.Users.Storage = services.Storage
	registerSiteSettings(router, services, origin)
	RegisterAuth(router, services.Auth, services.LoginLimiter, services.Settings, services.Users, origin)
	registerWorkspace(router, services.Auth, services.Users, origin)
	registerMessages(router, services.Auth, services.Users, origin)
	registerPersonal(router, services.Auth, services.Users, origin)
	registerContent(router, services, origin)
	registerEmail(router, services, origin)
	registerSMSAuth(router, services, origin)
	RegisterUsers(router, services.Auth, services.Users, origin)
	RegisterRoles(router, services.Auth, services.Roles, origin)
	RegisterParameters(router, services.Auth, services.Parameters, origin)
	registerBuiltinSettings(router, services, origin)
	registerThemeConfig(router, services, origin)
	RegisterDictionaries(router, services.Auth, services.Dictionaries, origin)

	registerBatches(router, services, origin)
	RegisterOperationLogs(router, services.Auth, services.OperationLogs)
	RegisterLoginLogs(router, services.Auth, services.LoginLogs)
	RegisterJobs(router, services.Auth, services.Jobs, origin, log)
	RegisterMonitor(router, services.Auth, services.Monitor)
	registerOpenApplications(router, services.Auth, services.OpenRegistry, origin)
	if services.OpenProvider != nil {
		provider := *services.OpenProvider
		provider.OnAuditCommitted = func(ctx context.Context) {
			system.InvalidateWorkspaceStats(ctx, services.Users.Stats, "", true)
		}
		registerOpenProtocol(router, openProtocol{
			provider: &provider, accounts: services.Auth, loginLimiter: services.LoginLimiter, users: services.Users, origin: origin,
			apiLimiter: services.APILimiter,
		})
	}
	if options.SwaggerEnabled {
		registerSwagger(router)
	}
	if err := registerFrontend(router, options.Frontend, system.Content{DB: services.Users.DB, Storage: services.Storage}); err != nil {
		return nil, err
	}
	return router, nil
}
