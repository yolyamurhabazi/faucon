package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lms.local/platform/internal/accountadministration"
	"lms.local/platform/internal/accountdeletion"
	"lms.local/platform/internal/accountgroups"
	"lms.local/platform/internal/avatars"
	"lms.local/platform/internal/badgeadministration"
	"lms.local/platform/internal/bundles"
	"lms.local/platform/internal/career"
	"lms.local/platform/internal/categoryadministration"
	"lms.local/platform/internal/commerce"
	"lms.local/platform/internal/community"
	"lms.local/platform/internal/configuration"
	"lms.local/platform/internal/contact"
	"lms.local/platform/internal/coursefilters"
	"lms.local/platform/internal/discovery"
	"lms.local/platform/internal/ecosystem"
	"lms.local/platform/internal/events"
	"lms.local/platform/internal/forums"
	"lms.local/platform/internal/freelance"
	"lms.local/platform/internal/identity"
	"lms.local/platform/internal/jobcategories"
	"lms.local/platform/internal/jobreferentials"
	"lms.local/platform/internal/impact"
	"lms.local/platform/internal/instructorapplications"
	"lms.local/platform/internal/iprestrictions"
	"lms.local/platform/internal/landings"
	"lms.local/platform/internal/learning"
	"lms.local/platform/internal/meetingbookings"
	"lms.local/platform/internal/meetingpackages"
	"lms.local/platform/internal/meetingsettings"
	"lms.local/platform/internal/messaging"
	"lms.local/platform/internal/notifications"
	"lms.local/platform/internal/people"
	"lms.local/platform/internal/platform/config"
	"lms.local/platform/internal/platform/dependencies"
	platformhttp "lms.local/platform/internal/platform/httpserver"
	"lms.local/platform/internal/platform/operations"
	"lms.local/platform/internal/productbadgeadministration"
	"lms.local/platform/internal/professional"
	"lms.local/platform/internal/projectworkspace"
	"lms.local/platform/internal/regions"
	"lms.local/platform/internal/relationships"
	"lms.local/platform/internal/research"
	"lms.local/platform/internal/roleadministration"
	"lms.local/platform/internal/sessionadministration"
	"lms.local/platform/internal/social"
	"lms.local/platform/internal/startupworkspace"
	"lms.local/platform/internal/store"
	"lms.local/platform/internal/storecategories"
	"lms.local/platform/internal/storefilters"
	"lms.local/platform/internal/storehighlights"
	"lms.local/platform/internal/storereviews"
	"lms.local/platform/internal/storediscounts"
	"lms.local/platform/internal/storeorders"
	"lms.local/platform/internal/storeproducts"
	"lms.local/platform/internal/storesettings"
	"lms.local/platform/internal/storesellers"
	"lms.local/platform/internal/storespecifications"
	"lms.local/platform/internal/tagadministration"
	"lms.local/platform/internal/trendingcategories"
	"lms.local/platform/internal/upcoming"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))

	dependencyContext, dependencyCancel := context.WithTimeout(context.Background(), 10*time.Second)
	resources, err := dependencies.Open(dependencyContext, cfg)
	dependencyCancel()
	if err != nil {
		logger.Error("platform dependencies unavailable", "error", err)
		os.Exit(1)
	}
	defer resources.Close()

	logger.Info("platform dependencies ready", "postgres", "ready", "redis", "ready")
	identityService, err := identity.NewService(
		identity.NewPostgresRepository(resources.Postgres()),
		identity.NewRedisLoginRateLimiter(resources.Redis()),
		cfg.AuthPepper,
		cfg.AuthSessionTTL,
	)
	if err != nil {
		logger.Error("identity service unavailable", "error", err)
		os.Exit(1)
	}
	mfaService, err := identity.NewMFAService(
		identity.NewPostgresMFARepository(resources.Postgres()),
		identityService,
		identity.NewRedisLoginRateLimiter(resources.Redis()),
		cfg.MFAEncryptionKey,
		cfg.AuthPepper,
		cfg.BrandName,
	)
	if err != nil {
		logger.Error("identity MFA service unavailable", "error", err)
		os.Exit(1)
	}
	identityService.EnableMFA(mfaService)
	challengeService, err := identity.NewChallengeService(
		identity.NewPostgresChallengeRepository(resources.Postgres()),
		identity.NewRedisLoginRateLimiter(resources.Redis()),
		cfg.AuthPepper,
	)
	if err != nil {
		logger.Error("identity challenge service unavailable", "error", err)
		os.Exit(1)
	}
	registrationService, err := identity.NewRegistrationService(
		identity.NewPostgresRegistrationRepository(resources.Postgres()),
		identityService,
		challengeService,
		identity.NewRedisLoginRateLimiter(resources.Redis()),
		cfg.AuthPepper,
		cfg.TermsPolicyVersion,
	)
	if err != nil {
		logger.Error("identity registration service unavailable", "error", err)
		os.Exit(1)
	}
	identityHandler, err := identity.NewHandler(identityService, challengeService, registrationService, logger, cfg)
	if err != nil {
		logger.Error("identity HTTP handler unavailable", "error", err)
		os.Exit(1)
	}
	identityHandler.EnableSessionSecurity(identityService).EnableMFA(mfaService)
	learningRepository := learning.NewPostgresRepository(resources.Postgres())
	learningHandler := learning.NewHandler(learningRepository, logger)
	identityMiddleware := identity.NewMiddleware(identityService, cfg.AuthCookieName, cfg.AuthCSRFCookie)
	ipRestrictionRepository := iprestrictions.NewPostgresRepository(resources.Postgres())
	ipResolver, err := iprestrictions.NewResolver(cfg.TrustedProxyCIDRs, cfg.TrustedCountryHeader)
	if err != nil {
		logger.Error("trusted proxy configuration invalid", "error", err)
		os.Exit(1)
	}
	ipRestrictionGuard, err := iprestrictions.NewGuard(context.Background(), ipRestrictionRepository, ipResolver, logger)
	if err != nil {
		logger.Error("IP restriction guard unavailable", "error", err)
		os.Exit(1)
	}
	ipRestrictionHandler := iprestrictions.NewHandler(ipRestrictionRepository, identityMiddleware, ipRestrictionGuard, logger)
	accountAdministrationHandler := accountadministration.NewHandler(accountadministration.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger, cfg.AuthPepper)
	accountDeletionHandler := accountdeletion.NewHandler(accountdeletion.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	accountGroupHandler := accountgroups.NewHandler(accountgroups.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	sessionAdministrationHandler := sessionadministration.NewHandler(sessionadministration.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	roleAdministrationHandler := roleadministration.NewHandler(roleadministration.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	badgeAdministrationHandler := badgeadministration.NewHandler(badgeadministration.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	productBadgeAdministrationHandler := productbadgeadministration.NewHandler(productbadgeadministration.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	researchRepository := research.NewPostgresRepository(resources.Postgres(), cfg.PublicWebURL).ConfigureFilePolicy(cfg.ResearchRequireAV)
	researchFiles, err := research.NewLocalResearchFileStore(cfg.ResearchStorageRoot, cfg.PrivateStorageRoot, cfg.LegacyPublicRoot)
	if err != nil {
		logger.Error("research file storage unavailable", "error", err)
		os.Exit(1)
	}
	researchHandler := research.NewHandler(researchRepository, logger, identityMiddleware).
		ConfigureInteroperability(cfg.PublicWebURL, cfg.BrandName+" Research Repository", cfg.SMTPFromAddress).
		EnableFileDelivery(researchFiles, cfg.AuthPepper, cfg.ResearchRequireAV).
		ConfigureFileAuthoring(cfg.ResearchFileMax, cfg.ResearchFileLimit)
	assignmentFiles, err := learning.NewLocalAssignmentFileStore(cfg.PrivateStorageRoot, cfg.LegacyPublicRoot, cfg.AssignmentFileMax)
	if err != nil {
		logger.Error("assignment file storage unavailable", "error", err)
		os.Exit(1)
	}
	learningDeliveryHandler := learning.NewDeliveryHandler(learningRepository, identityMiddleware, logger, assignmentFiles)
	courseAuthoringHandler := learning.NewCourseAuthoringHandler(learningRepository, identityMiddleware, logger)
	curriculumAuthoringHandler := learning.NewCurriculumAuthoringHandler(learningRepository, identityMiddleware, logger)
	curriculumActivityAuthoringHandler := learning.NewCurriculumActivityAuthoringHandler(learningRepository, identityMiddleware, logger, assignmentFiles)
	curriculumQuizQuestionAuthoringHandler := learning.NewCurriculumQuizQuestionAuthoringHandler(learningRepository, identityMiddleware, logger)
	certificateHandler := learning.NewCertificateHandler(learningRepository, identityMiddleware, logger)
	// Le dépôt commerce est partagé : il tient le grand livre, donc le
	// remboursement d'une ligne de commande boutique passe par lui.
	commerceRepository := commerce.NewPostgresRepository(resources.Postgres(), cfg.OrderDataEncryptionKey)
	commerceHandler := commerce.NewHandler(commerceRepository, identityMiddleware, logger)
	onlinePaymentHandler := commerce.NewOnlinePaymentHandler(commerce.NewOnlinePaymentService(resources.Postgres(), cfg.PaymentProvider, cfg.PaymentCheckoutURL, cfg.PublicWebURL, cfg.PaymentWebhookSecret), identityMiddleware, logger)
	productFiles, err := store.NewLocalProductFileStore(cfg.PrivateStorageRoot, cfg.LegacyPublicRoot, cfg.ProductFileMax)
	if err != nil {
		logger.Error("product file storage unavailable", "error", err)
		os.Exit(1)
	}
	storeHandler := store.NewAuthenticatedHandler(store.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger).EnableProductFiles(productFiles)
	professionalRepository := professional.NewPostgresRepository(resources.Postgres(), cfg.PublicWebURL)
	professionalHandler := professional.NewHandler(professionalRepository, logger).
		EnableCredentials(professionalRepository).
		EnableDashboard(professional.NewPostgresDashboardRepository(resources.Postgres(), cfg.PublicWebURL), identityMiddleware).
		EnablePortfolioEditor(professional.NewPostgresPortfolioEditorRepository(resources.Postgres(), cfg.PublicWebURL), identityMiddleware)
	ecosystemHandler := ecosystem.NewHandler(ecosystem.NewPostgresRepository(resources.Postgres(), cfg.PublicWebURL), logger)
	careerRepository := career.NewPostgresRepository(resources.Postgres(), cfg.PublicWebURL)
	careerHandler := career.NewHandler(careerRepository, logger).EnableApplications(careerRepository, identityMiddleware)
	messagingHandler := messaging.NewHandler(messaging.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	notificationHandler := notifications.NewHandler(notifications.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	impactHandler := impact.NewHandler(impact.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	relationshipHandler := relationships.NewHandler(relationships.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	socialHandler := social.NewHandler(social.NewPostgresRepository(resources.Postgres(), cfg.PublicWebURL, cfg.LegacySocialRoot), identityMiddleware, logger)
	projectWorkspaceHandler := projectworkspace.NewHandler(projectworkspace.NewPostgresRepository(resources.Postgres(), cfg.PublicWebURL), identityMiddleware, logger)
	freelanceHandler := freelance.NewHandler(freelance.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	startupWorkspaceHandler := startupworkspace.NewHandler(startupworkspace.NewPostgresRepository(resources.Postgres(), cfg.PublicWebURL), identityMiddleware, logger)
	discoveryHandler := discovery.NewHandler(discovery.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	peopleHandler := people.NewHandler(people.NewPostgresRepository(resources.Postgres(), cfg.PublicWebURL), identityMiddleware, logger)
	meetingBookingHandler := meetingbookings.NewHandler(meetingbookings.NewPostgresRepository(resources.Postgres(), cfg.PublicWebURL, cfg.OrderDataEncryptionKey), identityMiddleware, logger)
	meetingPackageHandler := meetingpackages.NewHandler(meetingpackages.NewPostgresRepository(resources.Postgres(), cfg.PublicWebURL, cfg.OrderDataEncryptionKey), identityMiddleware, logger)
	meetingSettingsHandler := meetingsettings.NewHandler(meetingsettings.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	instructorApplicationFiles, err := instructorapplications.NewLocalFileStore(cfg.PrivateStorageRoot)
	if err != nil {
		logger.Error("instructor application storage unavailable", "error", err)
		os.Exit(1)
	}
	instructorApplicationRepository := instructorapplications.NewPostgresRepository(resources.Postgres())
	instructorApplicationHandler := instructorapplications.NewHandler(instructorApplicationRepository, identityMiddleware, logger, instructorApplicationFiles, cfg.InstructorFileMax, cfg.InstructorRequireAV).
		EnableAdministration(instructorApplicationRepository)
	landingHandler := landings.NewHandler(landings.NewPostgresRepository(resources.Postgres()), logger)
	bundleHandler := bundles.NewHandler(bundles.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	upcomingHandler := upcoming.NewHandler(upcoming.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	contactRepository := contact.NewPostgresRepository(resources.Postgres())
	contactHandler, err := contact.NewHandler(contactRepository, identity.NewRedisLoginRateLimiter(resources.Redis()), identityMiddleware, logger, cfg.AuthPepper, cfg.PublicWebURL)
	if err != nil {
		logger.Error("contact HTTP handler unavailable", "error", err)
		os.Exit(1)
	}
	contactHandler.EnableAdministration(contactRepository)
	communityHandler := community.NewHandler(community.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	configurationRepository := configuration.NewPostgresRepository(resources.Postgres())
	configurationHandler := configuration.NewHandler(configurationRepository, logger).EnableAdministration(configurationRepository, identityMiddleware)
	forumHandler := forums.NewHandler(forums.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	eventHandler := events.NewHandler(events.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	operationsHandler := operations.NewHandler(operations.NewPostgresRepository(resources.Postgres(), resources.Redis(), cfg.OutboxEventStream), identityMiddleware, logger)
	regionRepository := regions.NewPostgresRepository(resources.Postgres())
	regionHandler := regions.NewHandler(regionRepository, logger).EnableAdministration(regionRepository, identityMiddleware)
	categoryAdministrationHandler := categoryadministration.NewHandler(categoryadministration.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	courseFilterHandler := coursefilters.NewHandler(coursefilters.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	tagAdministrationHandler := tagadministration.NewHandler(tagadministration.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	trendingCategoryHandler := trendingcategories.NewHandler(trendingcategories.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	storeCategoryHandler := storecategories.NewHandler(storecategories.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	storeHighlightHandler := storehighlights.NewHandler(storehighlights.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	storeFilterHandler := storefilters.NewHandler(storefilters.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	storeSpecificationHandler := storespecifications.NewHandler(storespecifications.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	storeReviewHandler := storereviews.NewHandler(storereviews.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	storeSellerHandler := storesellers.NewHandler(storesellers.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	storeDiscountHandler := storediscounts.NewHandler(storediscounts.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	storeProductHandler := storeproducts.NewHandler(storeproducts.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	// Le remboursement d'une ligne reste tenu par le paquet commerce, qui
	// porte le grand livre : storeorders ne fait que l'exposer.
	storeOrderHandler := storeorders.NewHandler(storeorders.NewPostgresRepository(resources.Postgres(), commerceRepository), identityMiddleware, logger)
	storeSettingsHandler := storesettings.NewHandler(storesettings.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	jobCategoryHandler := jobcategories.NewHandler(jobcategories.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	jobReferentialHandler := jobreferentials.NewHandler(jobreferentials.NewPostgresRepository(resources.Postgres()), identityMiddleware, logger)
	avatarHandler := avatars.NewHandler(avatars.NewPostgresRepository(resources.Postgres()), logger)
	server := platformhttp.NewWithAccessMiddleware(cfg, logger, resources, ipRestrictionGuard.Middleware, identityHandler, accountAdministrationHandler, accountDeletionHandler, accountGroupHandler, sessionAdministrationHandler, roleAdministrationHandler, badgeAdministrationHandler, productBadgeAdministrationHandler, ipRestrictionHandler, researchHandler, learningHandler, learningDeliveryHandler, courseAuthoringHandler, curriculumAuthoringHandler, curriculumActivityAuthoringHandler, curriculumQuizQuestionAuthoringHandler, certificateHandler, commerceHandler, onlinePaymentHandler, storeHandler, professionalHandler, ecosystemHandler, careerHandler, messagingHandler, notificationHandler, impactHandler, relationshipHandler, socialHandler, projectWorkspaceHandler, freelanceHandler, startupWorkspaceHandler, discoveryHandler, peopleHandler, meetingBookingHandler, meetingPackageHandler, meetingSettingsHandler, instructorApplicationHandler, landingHandler, bundleHandler, upcomingHandler, contactHandler, communityHandler, configurationHandler, forumHandler, eventHandler, operationsHandler, regionHandler, categoryAdministrationHandler, courseFilterHandler, tagAdministrationHandler, trendingCategoryHandler, storeCategoryHandler, storeHighlightHandler, storeFilterHandler, storeSpecificationHandler, storeReviewHandler, storeSellerHandler, storeDiscountHandler, storeProductHandler, storeOrderHandler, storeSettingsHandler, jobCategoryHandler, jobReferentialHandler, avatarHandler)

	shutdownContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverError := make(chan error, 1)
	go func() {
		logger.Info("api server starting", "address", cfg.HTTPAddress, "environment", cfg.Environment)
		serverError <- server.ListenAndServe()
	}()

	select {
	case err := <-serverError:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("api server stopped unexpectedly", "error", err)
			os.Exit(1)
		}
	case <-shutdownContext.Done():
		logger.Info("api server shutdown requested")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Error("api server graceful shutdown failed", "error", err)
		os.Exit(1)
	}

	logger.Info("api server stopped")
}
