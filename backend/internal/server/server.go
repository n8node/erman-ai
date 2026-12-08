package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/erman-ai/erman-ai/internal/config"
	"github.com/erman-ai/erman-ai/internal/handler"
	"github.com/erman-ai/erman-ai/internal/middleware"
	"github.com/erman-ai/erman-ai/internal/model"
	"github.com/erman-ai/erman-ai/internal/repository"
	"github.com/erman-ai/erman-ai/internal/service"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

type Server struct {
	cfg                 *config.Config
	router              chi.Router
	telegram            *service.TelegramService
	notificationMonitor *service.NotificationHealthMonitor
}

func New(cfg *config.Config, db *repository.Postgres, logger *slog.Logger) *Server {
	r := chi.NewRouter()
	authMW := middleware.NewAuth(cfg.JWTSecret)
	authRL := middleware.NewRateLimiter(10, time.Minute)

	userRepo := repository.NewUserRepository(db.Pool)
	runRepo := repository.NewToolRunRepository(db.Pool)
	planRepo := repository.NewPlanRepository(db.Pool)
	sharedRepo := repository.NewSharedReportRepository(db.Pool)
	leadRepo := repository.NewLeadRepository(db.Pool)
	proposalReqRepo := repository.NewProposalRequestRepository(db.Pool)
	projectInquiryRepo := repository.NewProjectInquiryRepository(db.Pool)
	inquiryTokenRepo := repository.NewInquiryVerificationTokenRepository(db.Pool)
	tooltipRepo := repository.NewTooltipRepository(db.Pool)
	translationRepo := repository.NewTranslationRepository(db.Pool)
	budgetConfigRepo := repository.NewCalculatorBudgetConfigRepository(db.Pool)
	strategyLLMRepo := repository.NewStrategyLLMSettingsRepository(db.Pool)
	legalRiskRepo := repository.NewLegalRiskRepository(db.Pool)
	legalScanLLMRepo := repository.NewLegalScanLLMSettingsRepository(db.Pool)
	smtpSettingsRepo := repository.NewSMTPSettingsRepository(db.Pool)
	paymentSettingsRepo := repository.NewPaymentSettingsRepository(db.Pool)
	telegramSettingsRepo := repository.NewTelegramSettingsRepository(db.Pool)
	telegramSupportThreadRepo := repository.NewTelegramSupportThreadRepository(db.Pool)
	telegramUserStateRepo := repository.NewTelegramUserStateRepository(db.Pool)
	telegramUrgentSendRepo := repository.NewTelegramUrgentSendRepository(db.Pool)
	telegramQueueRepo := repository.NewTelegramNotificationQueueRepository(db.Pool)
	maxSettingsRepo := repository.NewMaxSettingsRepository(db.Pool)
	yandexMetrikaSettingsRepo := repository.NewYandexMetrikaSettingsRepository(db.Pool)
	externalProjectRepo := repository.NewExternalProjectRepository(db.Pool)
	publicPageRepo := repository.NewPublicPageRepository(db.Pool)
	emailTokenRepo := repository.NewEmailVerificationTokenRepository(db.Pool)
	passwordResetTokenRepo := repository.NewPasswordResetTokenRepository(db.Pool)
	planCheckoutRepo := repository.NewPlanCheckoutRepository(db.Pool)
	consultationRepo := repository.NewConsultationRepository(db.Pool)
	geologicalJournalRepo := repository.NewGeologicalJournalRepository(db.Pool)
	audioTranscriptionRepo := repository.NewAudioTranscriptionRepository(db.Pool)
	videoTranscriptionRepo := repository.NewVideoTranscriptionRepository(db.Pool)

	usageLogRepo := repository.NewUsageLogRepository(db.Pool)

	smtpSettingsSvc := service.NewSMTPSettingsService(smtpSettingsRepo)
	paymentSettingsSvc := service.NewPaymentSettingsService(paymentSettingsRepo, cfg)
	mailSvc := service.NewMailService(smtpSettingsSvc)
	telegramAssets := service.NewTelegramAssets(cfg.TelegramAssetsDir)
	_ = telegramAssets.EnsureDir()
	telegramSettingsSvc := service.NewTelegramSettingsService(telegramSettingsRepo, telegramAssets, cfg, logger)
	if err := telegramSettingsSvc.EnsureEnvProxyPersisted(context.Background()); err != nil {
		logger.Warn("telegram proxy env sync failed", "err", err)
	}
	maxSettingsSvc := service.NewMaxSettingsService(maxSettingsRepo)
	yandexMetrikaSettingsSvc := service.NewYandexMetrikaSettingsService(yandexMetrikaSettingsRepo)
	maxSvc := service.NewMaxService(maxSettingsSvc, logger)
	maxSettingsSvc.BindRuntimeStatus(func() model.MaxBotRuntimeStatus {
		return maxSvc.CheckHealth(context.Background())
	})
	telegramSvc := service.NewTelegramService(
		telegramSettingsSvc,
		telegramSupportThreadRepo,
		telegramUserStateRepo,
		telegramUrgentSendRepo,
		telegramQueueRepo,
		mailSvc,
		maxSvc,
		telegramAssets,
		logger,
	)
	telegramSettingsSvc.BindRuntimeStatus(telegramSvc.GetRuntimeStatus)
	telegramSvc.Start()
	notificationMonitor := service.NewNotificationHealthMonitor(telegramSvc, maxSvc, mailSvc, logger)
	notificationMonitor.Start()
	emailVerifySvc := service.NewEmailVerificationService(userRepo, emailTokenRepo, mailSvc, telegramSvc, cfg)
	passwordResetSvc := service.NewPasswordResetService(userRepo, passwordResetTokenRepo, mailSvc, cfg)
	authSvc := service.NewAuthService(userRepo, authMW, emailVerifySvc, passwordResetSvc, telegramSvc)
	billingSvc := service.NewBillingService(planRepo, runRepo, userRepo)
	checkoutSvc := service.NewCheckoutService(planCheckoutRepo, userRepo, planRepo, paymentSettingsSvc, telegramSvc, cfg)
	calcSvc := service.NewCalculatorService(cfg, runRepo, planRepo)
	shareSvc := service.NewShareService(sharedRepo, runRepo, billingSvc)
	leadSvc := service.NewLeadService(leadRepo, runRepo)
	proposalReqSvc := service.NewProposalRequestService(proposalReqRepo, runRepo, userRepo, telegramSvc, cfg)
	projectInquirySvc := service.NewProjectInquiryService(projectInquiryRepo, inquiryTokenRepo, runRepo, userRepo, shareSvc, mailSvc, telegramSvc, cfg)
	consultationSvc := service.NewConsultationService(consultationRepo, userRepo, paymentSettingsSvc, telegramSvc, cfg)
	runSvc := service.NewRunService(runRepo, planRepo)
	tooltipSvc := service.NewTooltipService(tooltipRepo)
	translationSvc := service.NewTranslationService(translationRepo)
	budgetConfigSvc := service.NewCalculatorBudgetConfigService(budgetConfigRepo)
	llmSvc := service.NewLLMService(cfg)
	strategyLLMSvc := service.NewStrategyLLMSettingsService(strategyLLMRepo, cfg, llmSvc)
	legalScanLLMSvc := service.NewLegalScanLLMSettingsService(legalScanLLMRepo, strategyLLMSvc, cfg)
	legalRiskSvc := service.NewLegalRiskService(legalRiskRepo)
	strategySvc := service.NewStrategyService(cfg, runRepo, planRepo, billingSvc, llmSvc, strategyLLMSvc, usageLogRepo, logger)
	aiAssessmentSvc := service.NewAIAssessmentService(cfg, runRepo, planRepo, billingSvc, llmSvc, strategyLLMSvc, usageLogRepo)
	proposalSvc := service.NewProposalService(cfg, runRepo, planRepo, billingSvc, llmSvc, strategyLLMSvc, usageLogRepo, logger)
	auditSvc := service.NewAuditService(cfg, runRepo, planRepo, billingSvc, llmSvc, strategyLLMSvc, usageLogRepo, logger)
	legalScanSvc := service.NewLegalScanService(cfg, runRepo, planRepo, legalRiskRepo, billingSvc, llmSvc, legalScanLLMSvc, strategyLLMSvc, usageLogRepo, logger)
	planSvc := service.NewPlanService(planRepo)
	externalProjectSvc := service.NewExternalProjectService(externalProjectRepo)
	publicPageSvc := service.NewPublicPageService(publicPageRepo)
	adminUserSvc := service.NewAdminUserService(userRepo, planRepo, authMW, telegramSvc)
	geologicalJournalSvc := service.NewGeologicalJournalService(
		cfg.GeologicalJournalAssetsDir, cfg.JournalPreprocessorURL,
		geologicalJournalRepo, runRepo, planRepo,
		llmSvc, strategyLLMSvc, usageLogRepo, logger,
	)
	if err := geologicalJournalSvc.EnsureAssetDirs(); err != nil {
		logger.Error("geological journal asset directory unavailable", "error", err)
	}
	audioTranscriptionSvc := service.NewAudioTranscriptionService(
		cfg, audioTranscriptionRepo, runRepo, planRepo, billingSvc, llmSvc, strategyLLMSvc, usageLogRepo, logger,
	)
	if err := audioTranscriptionSvc.EnsureAssetDirs(); err != nil {
		logger.Error("audio transcription asset directory unavailable", "error", err)
	}
	videoTranscriptionSvc := service.NewVideoTranscriptionService(
		cfg, videoTranscriptionRepo, runRepo, planRepo, billingSvc, llmSvc, strategyLLMSvc, usageLogRepo, logger,
	)
	if err := videoTranscriptionSvc.EnsureAssetDirs(); err != nil {
		logger.Error("video transcription asset directory unavailable", "error", err)
	}

	authHandler := handler.NewAuthHandler(authSvc, authMW, cfg, projectInquiryRepo, proposalReqRepo)
	calcHandler := handler.NewCalculatorHandler(calcSvc, billingSvc, authSvc, cfg)
	runsHandler := handler.NewRunsHandler(runSvc)
	tooltipHandler := handler.NewTooltipHandler(tooltipSvc, authSvc)
	translationHandler := handler.NewTranslationHandler(translationSvc)
	budgetConfigHandler := handler.NewCalculatorBudgetConfigHandler(budgetConfigSvc)
	strategyLLMHandler := handler.NewStrategyLLMSettingsHandler(strategyLLMSvc)
	strategyHandler := handler.NewStrategyHandler(strategySvc, authSvc, billingSvc)
	aiAssessmentHandler := handler.NewAIAssessmentHandler(aiAssessmentSvc, authSvc)
	proposalHandler := handler.NewProposalHandler(proposalSvc, authSvc, billingSvc)
	auditHandler := handler.NewAuditHandler(auditSvc, authSvc)
	legalScanHandler := handler.NewLegalScanHandler(legalScanSvc, authSvc, billingSvc)
	legalRiskAdminHandler := handler.NewLegalRiskAdminHandler(legalRiskSvc)
	legalScanLLMHandler := handler.NewLegalScanLLMSettingsHandler(legalScanLLMSvc)
	planHandler := handler.NewPlanHandler(planSvc)
	adminUserHandler := handler.NewAdminUserHandler(adminUserSvc, authMW, cfg)
	smtpHandler := handler.NewSMTPSettingsHandler(smtpSettingsSvc, mailSvc)
	paymentHandler := handler.NewPaymentSettingsHandler(paymentSettingsSvc)
	paymentWebhookHandler := handler.NewPaymentWebhookHandler(paymentSettingsSvc, checkoutSvc, consultationSvc, logger)
	telegramHandler := handler.NewTelegramSettingsHandler(telegramSettingsSvc, telegramSvc)
	maxHandler := handler.NewMaxSettingsHandler(maxSettingsSvc, maxSvc)
	yandexMetrikaHandler := handler.NewYandexMetrikaSettingsHandler(yandexMetrikaSettingsSvc)
	externalProjectHandler := handler.NewExternalProjectHandler(externalProjectSvc)
	publicPageHandler := handler.NewPublicPageHandler(publicPageSvc)
	shareHandler := handler.NewShareHandler(shareSvc, authSvc, billingSvc, cfg, runRepo)
	leadHandler := handler.NewLeadHandler(leadSvc, authSvc)
	proposalReqHandler := handler.NewProposalRequestHandler(proposalReqSvc)
	projectInquiryHandler := handler.NewProjectInquiryHandler(projectInquirySvc, authSvc, cfg)
	consultationHandler := handler.NewConsultationHandler(consultationSvc)
	inquiryRL := middleware.NewRateLimiter(5, time.Hour)
	billingHandler := handler.NewBillingHandler(billingSvc, checkoutSvc, planRepo, runRepo)
	toolsHandler := handler.NewToolsHandler(planRepo, runRepo, billingSvc, geologicalJournalSvc, audioTranscriptionSvc, videoTranscriptionSvc)
	workspaceOIDCHandler := handler.NewWorkspaceOIDCHandler(userRepo, cfg)
	familySSOHandler := handler.NewFamilySSOHandler(userRepo, cfg)
	geologicalJournalHandler := handler.NewGeologicalJournalHandler(geologicalJournalSvc)
	geologicalJournalDocumentSvc := service.NewGeologicalJournalDocumentService(cfg.GeologicalJournalAssetsDir, geologicalJournalSvc, logger)
	geologicalJournalDocumentSvc.StartWorker(context.Background(), cfg.GeologicalJournalWorkerConcurrency)
	geologicalJournalDocumentHandler := handler.NewGeologicalJournalDocumentHandler(geologicalJournalDocumentSvc)
	audioTranscriptionHandler := handler.NewAudioTranscriptionHandler(audioTranscriptionSvc)
	videoTranscriptionHandler := handler.NewVideoTranscriptionHandler(videoTranscriptionSvc)

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)
	r.Use(middleware.Logging(logger))
	r.Use(middleware.CORS("*"))

	health := handler.NewHealthHandler(cfg, db)
	r.Get("/health", health.ServeHTTP)

	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/health", health.ServeHTTP)
		api.Get("/shared/{token}", shareHandler.GetPublic)
		api.Get("/public/tooltips", tooltipHandler.ListAnonymous)
		api.Get("/public/translations", translationHandler.ListPublic)
		api.Get("/public/calculator/budget-config", budgetConfigHandler.GetPublic)
		api.Get("/public/pages/slugs", publicPageHandler.ListSlugs)
		api.Get("/public/pages/{slug}", publicPageHandler.GetPublic)
		api.Get("/public/billing/plans", billingHandler.ListPlans)
		api.Get("/public/projects", externalProjectHandler.ListPublic)
		api.Get("/public/yandex-metrika", yandexMetrikaHandler.GetPublic)
		api.Get("/public/consultations/services", consultationHandler.ListPublicServices)
		api.Get("/public/consultations/slots", consultationHandler.ListSlots)
		api.With(inquiryRL.Middleware).Post("/public/consultations/bookings", consultationHandler.CreatePublicBooking)
		api.Post("/public/consultations/checkout", consultationHandler.CreateCheckout)
		api.With(inquiryRL.Middleware).Post("/public/project-inquiries", projectInquiryHandler.CreatePublic)
		api.Get("/public/project-inquiries/verify", projectInquiryHandler.Verify)
		api.Post("/billing/yookassa/webhook", paymentWebhookHandler.YookassaWebhook)
		api.Get("/billing/robokassa/result", paymentWebhookHandler.RobokassaResult)
		api.Post("/billing/robokassa/result", paymentWebhookHandler.RobokassaResult)
		api.Post("/billing/robokassa/result2", paymentWebhookHandler.RobokassaResult2)

		api.With(authMW.Required, authMW.SuperAdmin).Get("/workspace/access", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		api.Route("/workspace/oidc", func(oidc chi.Router) {
			oidc.Get("/", workspaceOIDCHandler.Root)
			oidc.Get("/.well-known/openid-configuration", workspaceOIDCHandler.Discovery)
			oidc.Get("/jwks", workspaceOIDCHandler.JWKS)
			oidc.With(authMW.Required, authMW.SuperAdmin).Get("/authorize", workspaceOIDCHandler.Authorize)
			oidc.Post("/token", workspaceOIDCHandler.Token)
			oidc.Get("/userinfo", workspaceOIDCHandler.UserInfo)
		})
		api.Route("/family/sso", func(sso chi.Router) {
			sso.With(authMW.Required).Get("/authorize", familySSOHandler.Authorize)
			sso.Post("/token", familySSOHandler.Token)
		})

		api.Route("/auth", func(auth chi.Router) {
			auth.Use(authRL.Middleware)
			auth.Post("/register", authHandler.Register)
			auth.Post("/verify-email", authHandler.VerifyEmail)
			auth.Post("/resend-verification", authHandler.ResendVerification)
			auth.Post("/forgot-password", authHandler.ForgotPassword)
			auth.Post("/reset-password", authHandler.ResetPassword)
			auth.Post("/email-status", authHandler.EmailStatus)
			auth.Post("/login", authHandler.Login)
			auth.Post("/logout", authHandler.Logout)

			auth.Group(func(protected chi.Router) {
				protected.Use(authMW.Required)
				protected.Get("/me", authHandler.Me)
				protected.Put("/me", authHandler.UpdateMe)
				protected.Post("/change-password", authHandler.ChangePassword)
				protected.Post("/onboarding", authHandler.Onboarding)
			})
		})

		api.Group(func(protected chi.Router) {
			protected.Use(authMW.Required)

			protected.Get("/tools", toolsHandler.List)
			protected.Get("/tools/calculator/budget-config", budgetConfigHandler.GetPublic)
			protected.Post("/tools/calculator/run", calcHandler.Run)
			protected.Post("/tools/calculator/export", calcHandler.Export)
			protected.Post("/tools/calculator/proposal-request", proposalReqHandler.Create)
			protected.Post("/tools/strategy/run", strategyHandler.Run)
			protected.Post("/tools/ai-assessment/run", aiAssessmentHandler.Run)
			protected.Post("/tools/ai-assessment/preview", aiAssessmentHandler.Preview)
			protected.Post("/tools/strategy/export", strategyHandler.Export)
			protected.Post("/tools/proposal/run", proposalHandler.Run)
			protected.Post("/tools/proposal/export", proposalHandler.Export)
			protected.Post("/tools/audit/run", auditHandler.Run)
			protected.Post("/tools/legal-scan/run", legalScanHandler.Run)
			protected.Post("/tools/legal-scan/export", legalScanHandler.Export)
			protected.Route("/tools/geological-journal", func(journal chi.Router) {
				journal.Post("/documents", geologicalJournalDocumentHandler.Create)
				journal.Get("/documents", geologicalJournalDocumentHandler.List)
				journal.Get("/documents/{id}", geologicalJournalDocumentHandler.Get)
				journal.Delete("/documents/{id}", geologicalJournalDocumentHandler.Delete)
				journal.Post("/documents/{id}/analyze", geologicalJournalDocumentHandler.StartAnalysis)
				journal.Post("/documents/{id}/llm", geologicalJournalDocumentHandler.LLMProcess)
				journal.Put("/documents/{document_id}/pages/{page_id}/result", geologicalJournalDocumentHandler.SavePageTableResult)
				journal.Post("/documents/{document_id}/pages/{page_id}/local-analyze", geologicalJournalDocumentHandler.AnalyzeSelectedPageLocally)
				journal.Post("/documents/{id}/chat", geologicalJournalDocumentHandler.Chat)
				journal.Put("/documents/{id}/sharing", geologicalJournalDocumentHandler.SetShared)
				journal.Get("/documents/{document_id}/pages/{page_id}/assets/{kind}", geologicalJournalDocumentHandler.PageAsset)
				journal.Post("/pages", geologicalJournalHandler.CreatePage)
				journal.Get("/pages", geologicalJournalHandler.ListPages)
				journal.Get("/pages/{id}", geologicalJournalHandler.GetPage)
				journal.Get("/pages/{id}/image", geologicalJournalHandler.PageImage)
				journal.Get("/pages/{id}/preprocessed-image", geologicalJournalHandler.PagePreprocessedImage)
				journal.Post("/pages/{id}/analyze", geologicalJournalHandler.Analyze)
				journal.Put("/pages/{id}/result", geologicalJournalHandler.SaveResult)
				journal.Delete("/pages/{id}", geologicalJournalHandler.DeletePage)
				journal.Get("/examples", geologicalJournalHandler.ListExamples)
				journal.Get("/examples/{id}/image", geologicalJournalHandler.ExampleImage)
			})
			protected.Route("/tools/audio-transcription", func(at chi.Router) {
				at.Post("/files", audioTranscriptionHandler.UploadFile)
				at.Get("/files", audioTranscriptionHandler.ListFiles)
				at.Get("/files/{id}", audioTranscriptionHandler.GetFile)
				at.Get("/files/{id}/download", audioTranscriptionHandler.DownloadTranscript)
				at.Post("/files/{id}/transcribe", audioTranscriptionHandler.TranscribeFile)
				at.Delete("/files/{id}", audioTranscriptionHandler.DeleteFile)
			})
			protected.Route("/tools/video-transcription", func(vt chi.Router) {
				vt.Post("/files", videoTranscriptionHandler.UploadFile)
				vt.Get("/files", videoTranscriptionHandler.ListFiles)
				vt.Get("/files/{id}", videoTranscriptionHandler.GetFile)
				vt.Get("/files/{id}/download", videoTranscriptionHandler.DownloadTranscript)
				vt.Post("/files/{id}/transcribe", videoTranscriptionHandler.TranscribeFile)
				vt.Delete("/files/{id}", videoTranscriptionHandler.DeleteFile)
			})
			protected.Get("/runs/{id}/stream", strategyHandler.Stream)

			protected.Get("/runs", runsHandler.List)
			protected.Get("/runs/{id}", runsHandler.Get)
			protected.Delete("/runs/{id}", runsHandler.Delete)
			protected.Post("/runs/{id}/share", shareHandler.Create)
			protected.Post("/leads", leadHandler.Create)
			protected.Get("/project-inquiries", projectInquiryHandler.ListMine)
			protected.Post("/project-inquiries", projectInquiryHandler.CreateAuthenticated)
			protected.Post("/consultations/bookings", consultationHandler.CreateAuthenticatedBooking)
			protected.Post("/consultations/checkout", consultationHandler.CreateCheckout)

			protected.Get("/billing/plan", billingHandler.Plan)
			protected.Get("/billing/plans", billingHandler.ListPlans)
			protected.Post("/billing/switch", billingHandler.SwitchPlan)
			protected.Post("/billing/checkout", billingHandler.CreateCheckout)
			protected.Get("/tooltips", tooltipHandler.ListPublic)
			protected.Get("/projects", externalProjectHandler.ListPublic)
		})

		api.Route("/admin", func(admin chi.Router) {
			admin.Use(authMW.Required)
			admin.Use(authMW.SuperAdmin)
			admin.Get("/tooltips", tooltipHandler.ListAdmin)
			admin.Put("/tooltips", tooltipHandler.BulkUpdateAdmin)
			admin.Put("/tooltips/{key}", tooltipHandler.UpdateAdmin)
			admin.Get("/plans/meta", planHandler.Meta)
			admin.Get("/plans", planHandler.List)
			admin.Get("/plans/{id}", planHandler.Get)
			admin.Post("/plans", planHandler.Create)
			admin.Put("/plans/{id}", planHandler.Update)
			admin.Get("/users", adminUserHandler.List)
			admin.Patch("/users/{id}", adminUserHandler.UpdatePlan)
			admin.Delete("/users/{id}", adminUserHandler.Delete)
			admin.Post("/users/{id}/impersonate", adminUserHandler.Impersonate)
			admin.Get("/proposal-requests", proposalReqHandler.ListAdmin)
			admin.Get("/proposal-requests/{id}", proposalReqHandler.GetAdmin)
			admin.Patch("/proposal-requests/{id}", proposalReqHandler.UpdateStatus)
			admin.Get("/project-inquiries", projectInquiryHandler.ListAdmin)
			admin.Get("/project-inquiries/{id}", projectInquiryHandler.GetAdmin)
			admin.Patch("/project-inquiries/{id}", projectInquiryHandler.UpdateStatus)
			admin.Get("/consultations/services", consultationHandler.ListAdminServices)
			admin.Post("/consultations/services", consultationHandler.CreateAdminService)
			admin.Put("/consultations/services/{id}", consultationHandler.UpdateAdminService)
			admin.Get("/consultations/services/{id}/availability", consultationHandler.GetAdminAvailability)
			admin.Put("/consultations/services/{id}/availability", consultationHandler.PutAdminAvailability)
			admin.Get("/consultations/bookings", consultationHandler.ListAdminBookings)
			admin.Patch("/consultations/bookings/{id}", consultationHandler.UpdateAdminBookingStatus)
			admin.Get("/calculator-budget", budgetConfigHandler.GetAdmin)
			admin.Put("/calculator-budget", budgetConfigHandler.UpdateAdmin)
			admin.Get("/strategy-llm", strategyLLMHandler.GetAdmin)
			admin.Put("/strategy-llm", strategyLLMHandler.UpdateAdmin)
			admin.Post("/strategy-llm/test-connection", strategyLLMHandler.TestConnection)
			admin.Get("/legal-risks", legalRiskAdminHandler.List)
			admin.Post("/legal-risks", legalRiskAdminHandler.Create)
			admin.Put("/legal-risks/{risk_id}", legalRiskAdminHandler.Update)
			admin.Get("/legal-scan-llm", legalScanLLMHandler.GetAdmin)
			admin.Put("/legal-scan-llm", legalScanLLMHandler.UpdateAdmin)
			admin.Get("/translations", translationHandler.SearchAdmin)
			admin.Put("/translations", translationHandler.BulkUpsertAdmin)
			admin.Put("/translations/item", translationHandler.UpsertAdmin)
			admin.Delete("/translations/{key}", translationHandler.DeleteAdmin)
			admin.Get("/email-smtp", smtpHandler.GetAdmin)
			admin.Put("/email-smtp", smtpHandler.UpdateAdmin)
			admin.Post("/email-smtp/test", smtpHandler.SendTest)
			admin.Get("/payments", paymentHandler.GetAdmin)
			admin.Put("/payments", paymentHandler.UpdateAdmin)
			admin.Post("/payments/test", paymentHandler.TestConnection)
			admin.Get("/telegram", telegramHandler.GetAdmin)
			admin.Put("/telegram", telegramHandler.UpdateAdmin)
			admin.Get("/telegram/status", telegramHandler.GetStatus)
			admin.Post("/telegram/restart", telegramHandler.Restart)
			admin.Post("/telegram/test", telegramHandler.SendTest)
			admin.Get("/telegram/queue", telegramHandler.ListQueue)
			admin.Post("/telegram/queue/{id}/retry", telegramHandler.RetryQueueItem)
			admin.Post("/telegram/start-image", telegramHandler.UploadStartImage)
			admin.Get("/telegram/start-image", telegramHandler.GetStartImage)
			admin.Get("/max", maxHandler.GetAdmin)
			admin.Put("/max", maxHandler.UpdateAdmin)
			admin.Get("/max/status", maxHandler.GetStatus)
			admin.Post("/max/test", maxHandler.SendTest)
			admin.Get("/yandex-metrika", yandexMetrikaHandler.GetAdmin)
			admin.Put("/yandex-metrika", yandexMetrikaHandler.UpdateAdmin)
			admin.Get("/projects", externalProjectHandler.ListAdmin)
			admin.Post("/projects", externalProjectHandler.Create)
			admin.Put("/projects/{id}", externalProjectHandler.Update)
			admin.Delete("/projects/{id}", externalProjectHandler.Delete)
			admin.Get("/public-pages", publicPageHandler.ListAdmin)
			admin.Post("/public-pages", publicPageHandler.CreateAdmin)
			admin.Put("/public-pages/{id}", publicPageHandler.UpdateAdmin)
			admin.Delete("/public-pages/{id}", publicPageHandler.DeleteAdmin)
			admin.Route("/geological-journal", func(journal chi.Router) {
				journal.Get("/settings", geologicalJournalHandler.GetSettings)
				journal.Put("/settings", geologicalJournalHandler.PutSettings)
				journal.Post("/models/refresh", geologicalJournalHandler.RefreshModels)
				journal.Post("/ocr/test", geologicalJournalHandler.TestOCR)
				journal.Get("/access", geologicalJournalHandler.ListAccess)
				journal.Put("/access/{user_id}", geologicalJournalHandler.PutAccess)
				journal.Get("/examples", geologicalJournalHandler.AdminListExamples)
				journal.Post("/examples", geologicalJournalHandler.AdminCreateExample)
				journal.Put("/examples/{id}", geologicalJournalHandler.AdminUpdateExample)
				journal.Delete("/examples/{id}", geologicalJournalHandler.AdminDeleteExample)
			})
			admin.Route("/audio-transcription", func(at chi.Router) {
				at.Get("/settings", audioTranscriptionHandler.GetSettings)
				at.Put("/settings", audioTranscriptionHandler.PutSettings)
				at.Get("/access", audioTranscriptionHandler.ListAccess)
				at.Put("/access/{user_id}", audioTranscriptionHandler.PutAccess)
			})
			admin.Route("/video-transcription", func(vt chi.Router) {
				vt.Get("/settings", videoTranscriptionHandler.GetSettings)
				vt.Put("/settings", videoTranscriptionHandler.PutSettings)
				vt.Get("/access", videoTranscriptionHandler.ListAccess)
				vt.Put("/access/{user_id}", videoTranscriptionHandler.PutAccess)
			})
		})
	})

	return &Server{
		cfg:                 cfg,
		router:              r,
		telegram:            telegramSvc,
		notificationMonitor: notificationMonitor,
	}
}

func (s *Server) Shutdown() {
	if s.notificationMonitor != nil {
		s.notificationMonitor.Stop()
	}
	if s.telegram != nil {
		s.telegram.Stop()
	}
}

func (s *Server) Handler() http.Handler {
	return s.router
}

func (s *Server) Addr() string {
	return ":" + s.cfg.ServerPort
}
