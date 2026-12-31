package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/jobs"
	"gin-admin-api/internal/modules/member"
	"gin-admin-api/internal/modules/system/handler"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/modules/taskcenter"
	platformauth "gin-admin-api/internal/platform/auth"
	"gin-admin-api/internal/platform/authz"
	"gin-admin-api/internal/platform/cache"
	platformcaptcha "gin-admin-api/internal/platform/captcha"
	"gin-admin-api/internal/platform/database"
	"gin-admin-api/internal/platform/health"
	platformlogger "gin-admin-api/internal/platform/logger"
	platformsession "gin-admin-api/internal/platform/session"
	httptransport "gin-admin-api/internal/transport/http"
	adminroutes "gin-admin-api/internal/transport/http/admin"
	approutes "gin-admin-api/internal/transport/http/app"
)

type App struct {
	Queue    jobs.Queue
	notifier *redis.Client
	config   config.Config
	log      *slog.Logger
	server   *http.Server
	db       *gorm.DB
	redis    *redis.Client
	health   *health.Checker
	authz    *authz.Enforcer
}

func New() (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	log := platformlogger.New(cfg.App.Environment)
	ctx := context.Background()
	db, err := database.Open(ctx, cfg.Database, log)
	if err != nil {
		return nil, err
	}
	redisClient, err := cache.Open(ctx, cfg.Redis, log)
	if err != nil {
		_ = database.Close(db)
		return nil, err
	}
	var notifier *redis.Client
	if cfg.JobsEnabled {
		notifier = cache.WorkerClient(cfg.Redis)
		if err = jobs.BindStream(db, notifier, cfg.Redis.KeyPrefix); err != nil {
			_ = notifier.Close()
			_ = redisClient.Close()
			_ = database.Close(db)
			return nil, err
		}
	}
	queue := jobs.NewQueue(db, cfg.JobsEnabled)
	initialized := false
	defer func() {
		if !initialized {
			if notifier != nil {
				_ = notifier.Close()
			}
			_ = redisClient.Close()
			_ = database.Close(db)
		}
	}()
	healthChecker := health.New(db, redisClient)
	authorization, err := authz.New(db)
	if err != nil {
		return nil, err
	}
	repository := repository.New(db, cfg.Admin.Auth)
	authorizationService := service.NewAuthorizationService(repository, authorization)
	if err := authorizationService.Rebuild(ctx); err != nil {
		log.Warn("admin authorization unavailable at startup")
	}
	adminSessionStore := platformsession.NewStore(redisClient, cfg.Redis.KeyPrefix+"admin:")
	adminAuthService := service.NewAdminAuthService(
		repository, platformauth.NewTokenManager(cfg.Admin.JWT), cfg.Admin.Auth,
		adminSessionStore,
	)
	adminCaptchaService := service.NewCaptchaService(
		platformcaptcha.NewStore(redisClient, cfg.Redis.KeyPrefix+"admin:"),
		cfg.Admin.JWT.Secret,
		cfg.Admin.Captcha.TTL,
	)
	adminAuthHandler := handler.NewAdminAuthHandler(adminAuthService, repository, adminCaptchaService)
	userHandler := handler.NewUserHandler(service.NewUserService(repository, cfg.Admin.Auth.PasswordMinLen, authorizationService))
	roleHandler := handler.NewRoleHandler(service.NewRoleService(repository, authorizationService))
	permissionHandler := handler.NewPermissionHandler(service.NewPermissionService(repository, authorizationService))
	organizationHandler := handler.NewOrganizationHandler(service.NewOrganizationService(repository))
	dictionaryHandler := handler.NewDictionaryHandler(service.NewDictionaryService(repository))
	monitoringHandler := handler.NewMonitoringHandler(service.NewMonitoringService(repository, adminSessionStore))
	auditService := service.NewAuditService(repository)
	memberAuth, err := member.NewService(db, platformauth.NewTokenManager(cfg.MemberJWT), platformsession.NewMemberStore(redisClient, cfg.Redis.KeyPrefix+"app:"), cfg.MemberJWT)
	if err != nil {
		return nil, err
	}
	center := &taskcenter.Center{SessionActive: repository.SessionActive, DB: db, Auth: authorization, Audit: auditService, Writes: cfg.JobsEnabled && cfg.TaskWrites, Scheduling: cfg.TaskScheduler}
	if err = configureCenter(center, cfg); err != nil {
		return nil, err
	}
	router, err := httptransport.NewRouter(cfg, log, healthChecker, httptransport.Dependencies{
		App: approutes.Dependencies{PublicModules: []approutes.RouteRegistrar{memberAuth.RegisterPublic}, AuthenticatedModules: []approutes.RouteRegistrar{memberAuth.RegisterAuthenticated}, AuthenticateMember: memberAuth.AuthenticateMember},
		Admin: adminroutes.Dependencies{
			Modules: []adminroutes.RouteRegistrar{center.Register}, AuthHandler: adminAuthHandler, AuthService: adminAuthService, Authorizer: authorization,
			UserHandler: userHandler, RoleHandler: roleHandler, PermissionHandler: permissionHandler,
			OrganizationHandler: organizationHandler, DictionaryHandler: dictionaryHandler,
			MonitoringHandler: monitoringHandler, AuditService: auditService,
		},
	})
	if err != nil {
		return nil, err
	}
	initialized = true
	return &App{
		Queue:    queue,
		notifier: notifier,
		config:   cfg,
		log:      log,
		db:       db,
		redis:    redisClient,
		health:   healthChecker,
		authz:    authorization,
		server: &http.Server{
			Addr:              cfg.App.HTTPAddr,
			Handler:           router,
			ReadHeaderTimeout: cfg.App.ReadHeaderTimeout,
			ReadTimeout:       cfg.App.ReadTimeout,
			WriteTimeout:      cfg.App.WriteTimeout,
			IdleTimeout:       cfg.App.IdleTimeout,
			MaxHeaderBytes:    cfg.App.MaxHeaderBytes,
		},
	}, nil
}

func (a *App) Run(ctx context.Context) error {
	go a.authz.Monitor(ctx)
	errorsChannel := make(chan error, 1)
	go func() {
		a.log.Info("starting HTTP server", "address", a.server.Addr, "environment", a.config.App.Environment)
		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errorsChannel <- err
			return
		}
		errorsChannel <- nil
	}()

	if a.notifier != nil {
		defer a.notifier.Close()
	}
	select {
	case err := <-errorsChannel:
		return err
	case <-ctx.Done():
		a.health.MarkClosing()
		shutdownContext, cancel := context.WithTimeout(context.Background(), a.config.App.ShutdownTimeout)
		defer cancel()
		a.log.Info("shutting down HTTP server")
		serverErr := a.server.Shutdown(shutdownContext)
		redisErr := a.redis.Close()
		databaseErr := database.Close(a.db)
		return errors.Join(serverErr, redisErr, databaseErr)
	}
}
