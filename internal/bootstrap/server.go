package bootstrap

import (
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"reply/internal/ai/mcps"
	_ "reply/internal/ai/runtime"
	"reply/internal/handlers/api"
	"reply/internal/handlers/dashboard"
	"reply/internal/middleware"
	"reply/internal/pkg/config"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/ginx"
	"reply/internal/pkg/httpx"
	"reply/internal/pkg/i18nx"
	"reply/internal/pkg/tracex"
	"reply/internal/services"
	"reply/internal/services/storage"
	webspa "reply/web"

	"github.com/gin-gonic/gin"
	"github.com/mlogclub/simple/web"

	_ "reply/internal/services/wx_callback_handlers"
)

func NewServer() (*gin.Engine, error) {
	cfg := config.Current()
	i18nx.SetDefaultLocale(cfg.LanguageOrDefault())

	gin.SetMode(gin.ReleaseMode)
	printBanner()

	app := gin.New()

	// Gin defaults to trusting every proxy, which makes ClientIP() return the
	// leftmost X-Forwarded-For value - a header any caller can set. Everything
	// keyed on a client address depends on this being settled first: the login
	// credential log, the user's last login IP, and any abuse control.
	if platform := cfg.Server.TrustedPlatformHeader(); platform != "" {
		app.TrustedPlatform = platform
	}
	if err := app.SetTrustedProxies(cfg.Server.TrustedProxiesOrDefault()); err != nil {
		return nil, fmt.Errorf("invalid server.trustedProxies: %w", err)
	}

	app.Use(requestIDMiddleware())
	app.Use(corsMiddleware())
	app.Use(gin.Recovery())
	app.Use(requestLogMiddleware())
	app.Use(maxBodySizeMiddleware())
	app.Use(i18nx.Middleware())

	addRouter(app)

	handleSpa(app)

	storageGroup := app.Group(cfg.Storage.Local.BaseURL, assetResponseHeaders())
	storageGroup.StaticFS("", ginx.StaticFiles(cfg.Storage.Local.Root))

	return app, nil
}

// assetResponseHeaders guards the locally stored assets.
//
// Those files are user-supplied bytes served from this application's own origin,
// so a response a browser renders inline is same-origin content. nosniff stops a
// browser reinterpreting the payload, and forcing a download for anything that is
// not previewable media means a document type that slipped in before this policy
// existed still cannot run as a page.
func assetResponseHeaders() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("X-Content-Type-Options", "nosniff")
		if !storage.IsPreviewableExtension(path.Ext(ctx.Request.URL.Path)) {
			ctx.Header("Content-Disposition", "attachment")
		}
		ctx.Next()
	}
}

func corsMiddleware() gin.HandlerFunc {
	allowedOrigins := config.Current().Server.CORS.AllowedOrigins
	allowHeaders := "Origin, Content-Type, Accept, Authorization, X-Requested-With, X-Guest-Id, X-Channel-Id, X-External-Id, X-External-Name, X-Customer-Session-Token, X-Customer-Session-Expires-At, X-Reply-Entry-Code, " + constants.TenantHeader
	exposeHeaders := "Content-Length, Content-Type, Authorization, X-Guest-Id, X-Channel-Id, X-External-Id, X-External-Name, X-Customer-Session-Token, X-Customer-Session-Expires-At"
	allowMethods := "GET, POST, PUT, PATCH, DELETE, OPTIONS"
	allowedOriginSet := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		origin = strings.TrimRight(strings.TrimSpace(origin), "/")
		if origin == "" {
			continue
		}
		allowedOriginSet[origin] = struct{}{}
	}
	return func(ctx *gin.Context) {
		if isWebsocketUpgrade(ctx) {
			ctx.Next()
			return
		}
		origin := strings.TrimRight(strings.TrimSpace(ctx.GetHeader("Origin")), "/")
		if origin != "" {
			ctx.Header("Vary", "Origin")
			if _, ok := allowedOriginSet[origin]; !ok {
				if ctx.Request.Method == http.MethodOptions {
					ctx.AbortWithStatus(http.StatusForbidden)
					return
				}
				ctx.Next()
				return
			}
			ctx.Header("Access-Control-Allow-Origin", origin)
			ctx.Header("Access-Control-Allow-Methods", allowMethods)
			ctx.Header("Access-Control-Allow-Headers", allowHeaders)
			ctx.Header("Access-Control-Expose-Headers", exposeHeaders)
			ctx.Header("Access-Control-Max-Age", "600")
		}
		if ctx.Request.Method == http.MethodOptions {
			ctx.AbortWithStatus(http.StatusNoContent)
			return
		}
		ctx.Next()
	}
}

func requestIDMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		requestID := tracex.EnsureRequestID(ctx.GetHeader(tracex.RequestIDHeader))
		ctx.Set(tracex.GinRequestIDKey, requestID)
		if requestID != "" {
			ctx.Header(tracex.RequestIDHeader, requestID)
		}
		ctx.Next()
	}
}

func requestLogMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		start := time.Now()
		path := ctx.Request.URL.Path
		method := ctx.Request.Method
		requestID, _ := ctx.Get(tracex.GinRequestIDKey)
		ctx.Next()

		slog.Info("http request",
			"requestId", requestID,
			"method", method,
			"path", path,
			"status", ctx.Writer.Status(),
			"elapsed", time.Since(start).Milliseconds(),
			"clientIp", ctx.ClientIP(),
		)
	}
}

func maxBodySizeMiddleware() gin.HandlerFunc {
	limit := config.Current().Storage.MaxRequestBodySizeBytes()
	return func(ctx *gin.Context) {
		ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, limit)
		ctx.Next()
	}
}

func isWebsocketUpgrade(ctx *gin.Context) bool {
	if !strings.EqualFold(ctx.GetHeader("Upgrade"), "websocket") {
		return false
	}
	return strings.Contains(strings.ToLower(ctx.GetHeader("Connection")), "upgrade")
}

func addRouter(app *gin.Engine) {
	limits := newPublicRateLimits(config.Current().Server.RateLimit)

	app.Any("/api/mcp", gin.WrapH(mcps.NewHTTPHandler()))

	apiGroup := app.Group("/api")
	apiGroup.GET("/health", api.Health)
	apiGroup.GET("/config", api.PublicConfig)
	apiGroup.GET("/avatar/user/:userId", api.AvatarUserGet)
	apiGroup.GET("/avatar/agent/:agentProfileId", api.AvatarAgentGet)
	registerApiAuthRoutes(apiGroup.Group("/auth"), limits)
	registerApiChannelRoutes(apiGroup.Group("/channel"))
	registerApiCustomerRoutes(apiGroup.Group("/customer"), limits)
	registerApiConversationRoutes(apiGroup.Group("/conversation", middleware.ExternalUserMiddleware))
	registerApiMessageRoutes(apiGroup.Group("/message", middleware.ExternalUserMiddleware), limits)
	registerApiWebhookRoutes(apiGroup.Group("/webhooks"))

	wsGroup := app.Group("/api/ws")
	wsGroup.GET("/dashboard", middleware.AuthMiddleware, middleware.TenantScopedMiddleware, services.WsService.HandleDashboardWS)
	wsGroup.GET("/dashboard/notification", middleware.AuthMiddleware, middleware.TenantScopedMiddleware, services.WsService.HandleDashboardNotificationWS)
	wsGroup.GET("/open", services.WsService.HandleOpenWS)

	staffGroup := app.Group("/api/dashboard", middleware.AuthMiddleware)
	registerDashboardOrganizationRoutes(staffGroup.Group("/organization"))
	staffGroup.POST("/user/change_password", dashboard.UserPostChange_password)
	platformGroup := staffGroup.Group("", middleware.PlatformAdminMiddleware)
	registerDashboardUserRoutes(platformGroup.Group("/user"))
	registerDashboardRoleRoutes(platformGroup.Group("/role"))
	registerDashboardPermissionRoutes(platformGroup.Group("/permission"))
	registerDashboardSessionRoutes(platformGroup.Group("/session"))
	tenantScopedGroup := staffGroup.Group("", middleware.TenantScopedMiddleware)
	registerDashboardAgentRoutes(tenantScopedGroup.Group("/agent"))
	registerDashboardAgentTeamRoutes(tenantScopedGroup.Group("/agent-team"))
	registerDashboardAgentTeamScheduleRoutes(tenantScopedGroup.Group("/agent-team-schedule"))

	registerDashboardKnowledgeBaseRoutes(tenantScopedGroup.Group("/knowledge-base"))
	registerDashboardKnowledgeDirectoryRoutes(tenantScopedGroup.Group("/knowledge-directory"))
	registerDashboardKnowledgeDocumentRoutes(tenantScopedGroup.Group("/knowledge-document"))
	registerDashboardKnowledgeFAQRoutes(tenantScopedGroup.Group("/knowledge-faq"))
	registerDashboardKnowledgeRetrieveRoutes(tenantScopedGroup.Group("/knowledge-retrieve"))
	registerDashboardKnowledgeRetrieveLogRoutes(tenantScopedGroup.Group("/knowledge-retrieve-log"))

	registerDashboardAIAgentRoutes(tenantScopedGroup.Group("/ai-agent"))
	registerDashboardAIWorkflowRoutes(tenantScopedGroup.Group("/ai-workflow"))
	registerDashboardAgentRunRoutes(tenantScopedGroup.Group("/agent-run"))
	registerDashboardAIConfigRoutes(tenantScopedGroup.Group("/ai-config"))

	dashboardGroup := staffGroup.Group("", middleware.DefaultTenantBusinessMiddleware)
	registerDashboardDashboardRoutes(tenantScopedGroup.Group("/dashboard"))
	registerDashboardCompanyRoutes(tenantScopedGroup.Group("/company"))
	registerDashboardCustomerRoutes(tenantScopedGroup.Group("/customer"))
	registerDashboardCustomerContactRoutes(tenantScopedGroup.Group("/customer-contact"))
	registerDashboardTagRoutes(tenantScopedGroup.Group("/tag"))
	registerDashboardConversationRoutes(tenantScopedGroup.Group("/conversation"), dashboardGroup.Group("/conversation"))
	registerDashboardTicketRoutes(tenantScopedGroup.Group("/ticket"))
	registerDashboardNotificationRoutes(tenantScopedGroup.Group("/notification"))
	registerDashboardQuickReplyRoutes(dashboardGroup.Group("/quick-reply"))
	registerDashboardChannelRoutes(tenantScopedGroup.Group("/channel"), dashboardGroup.Group("/channel"))
	registerDashboardAssetRoutes(dashboardGroup.Group("/asset"))
	registerDashboardSkillDefinitionRoutes(dashboardGroup.Group("/skill-definition"))
	registerDashboardMCPRoutes(dashboardGroup.Group("/mcp"))

	thirdGroup := app.Group("/api/third")
	registerThirdWechatRoutes(thirdGroup.Group("/wechat"))
	registerThirdTelegramRoutes(thirdGroup.Group("/telegram"))
	registerThirdZaloRoutes(thirdGroup.Group("/zalo"))
	registerThirdSlackRoutes(thirdGroup.Group("/slack"))
	registerThirdDiscordRoutes(thirdGroup.Group("/discord"))
	registerThirdLarkRoutes(thirdGroup.Group("/lark"))
	registerThirdEmailRoutes(thirdGroup.Group("/email"))
}

func handleSpa(app *gin.Engine) {
	cfg := config.Current()

	notFound := func(ctx *gin.Context) {
		httpx.WriteHttpStatusJSON(ctx, http.StatusNotFound, web.JsonErrorCode(http.StatusNotFound, i18nx.T(ctx, "error.notFound")))
	}
	app.GET("/support", notFound)
	app.HEAD("/support", notFound)
	ginx.HandleSPA(app, ginx.SPAOptions{
		Root:         "./web/out",
		EmbeddedFS:   webspa.SPA,
		EmbeddedRoot: "out",
		DirOptions: ginx.DirOptions{
			ShowList:  false,
			SPA:       true,
			IndexName: "index.html",
		},
		NotFoundPrefixes: func() []string {
			notFoundPrefixes := []string{"/api/", "/support/docs", "/support/community", "/support/profile", "/support/login", "/dashboard/support"}
			if baseURL := strings.TrimRight(cfg.Storage.Local.BaseURL, "/"); baseURL != "" {
				notFoundPrefixes = append(notFoundPrefixes, baseURL+"/")
			}
			return notFoundPrefixes
		}(),
		NotFoundHandler: notFound,
	})
}
