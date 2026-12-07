package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"

	"lms.local/platform/internal/contact"
	"lms.local/platform/internal/identity"
	"lms.local/platform/internal/platform/config"
	"lms.local/platform/internal/platform/dependencies"
	"lms.local/platform/internal/platform/mailer"
)

func main() {
	once := flag.Bool("once", false, "process at most one available message and exit")
	flag.Parse()
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	if !cfg.SMTPEnabled {
		logger.Error("identity email worker is disabled; set LMS_SMTP_ENABLED=true after configuring SMTP")
		os.Exit(2)
	}
	sender, err := mailer.NewSMTPSender(mailer.Configuration{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
		Encryption: cfg.SMTPEncryption, FromAddress: cfg.SMTPFromAddress, FromName: cfg.SMTPFromName,
		Timeout: 20 * time.Second,
	})
	if err != nil {
		logger.Error("identity email transport configuration is invalid")
		os.Exit(2)
	}
	dependencyContext, dependencyCancel := context.WithTimeout(context.Background(), 10*time.Second)
	resources, err := dependencies.Open(dependencyContext, cfg)
	dependencyCancel()
	if err != nil {
		logger.Error("platform dependencies unavailable")
		os.Exit(1)
	}
	defer resources.Close()
	worker, err := identity.NewChallengeDeliveryWorker(
		identity.NewPostgresChallengeDeliveryRepository(resources.Postgres()), sender,
		"identity-mail-"+uuid.NewString(), cfg.PublicWebURL, cfg.BrandName, cfg.AuthPepper,
	)
	if err != nil {
		logger.Error("identity email worker configuration is invalid")
		os.Exit(2)
	}
	contactWorker, err := contact.NewReplyDeliveryWorker(
		contact.NewPostgresRepository(resources.Postgres()), sender,
		"contact-mail-"+uuid.NewString(), cfg.BrandName,
	)
	if err != nil {
		logger.Error("contact reply email worker configuration is invalid")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *once {
		processed, err := worker.RunOnce(ctx)
		if err == nil && !processed {
			processed, err = contactWorker.RunOnce(ctx)
		}
		if err != nil {
			logger.Error("email delivery failed")
			os.Exit(1)
		}
		logger.Info("identity email worker completed", "processed", processed)
		return
	}
	logger.Info("identity email worker started")
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		for range 25 {
			processed, err := worker.RunOnce(ctx)
			if err == nil && !processed {
				processed, err = contactWorker.RunOnce(ctx)
			}
			if err != nil {
				logger.Error("email delivery failed")
				break
			}
			if !processed {
				break
			}
		}
		select {
		case <-ctx.Done():
			logger.Info("identity email worker stopped")
			return
		case <-ticker.C:
		}
	}
}
