package main

import (
	"context"
	"errors"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/container"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if needsEmailSupervisor(os.Getpid(), os.Getenv("NOTIFICATION_ENABLE_EMAIL")) || needsEmailSupervisor(os.Getpid(), os.Getenv("NOTIFICATION_SYNTHETIC_PREMIUM_MAIL")) {
		os.Exit(superviseEmailServer())
	}
	version, err := postgres.ExpectedSchemaVersion(os.Getenv("NOTIFICATION_SCHEMA_VERSION"))
	if err != nil || !validFollowSelection(os.Getenv, version) || validateInAppReports(os.Getenv, version) != nil || validateEmailSelection(os.Getenv, version) != nil || validateReminderIntakeSelection(os.Getenv, version) != nil || validateModerationSelection(os.Getenv) != nil || validateDigestSelection(os.Getenv) != nil || os.Getenv("NOTIFICATION_DATABASE_URL") == "" || (os.Getenv("NOTIFICATION_ENABLE_FEATURES") != "" && os.Getenv("NOTIFICATION_ENABLE_FEATURES") != "inbox,realtime") {
		log.Fatal("Notification requires owning runtime database and supported feature selection")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	startup, stop := context.WithTimeout(ctx, 5*time.Second)
	pool, err := postgres.OpenRuntime(startup, os.Getenv("NOTIFICATION_DATABASE_URL"), version)
	stop()
	if err != nil {
		log.Fatal("Notification owning schema/runtime-role readiness failed")
	}
	defer pool.Close()
	startup, stop = context.WithTimeout(ctx, 5*time.Second)
	var app *container.App
	var cleanup func()
	if os.Getenv("NOTIFICATION_ENABLE_FEATURES") == "inbox,realtime" {
		app, cleanup, err = minimumRuntime(ctx, pool, version)
	} else {
		app, err = container.New(startup, container.DefaultConfig(), func(c context.Context) error { return postgres.VerifySchemaVersion(c, pool, version) })
	}
	if cleanup != nil {
		defer cleanup()
	}
	stop()
	if err != nil {
		log.Fatal("Notification composition failed")
	}
	defer func() {
		if app.Close(context.Background()) != nil {
			log.Fatal("Notification worker failed to join; terminating before dependency cleanup")
		}
	}()
	done := make(chan error, 1)
	go func() {
		if app.Server.TLSConfig != nil {
			done <- app.Server.ListenAndServeTLS("", "")
			return
		}
		done <- app.Server.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		if app.Close(context.Background()) != nil {
			log.Fatal("Notification worker failed to join; terminating before dependency cleanup")
		}
		<-done
	case <-app.WorkerErrors:
		log.Print("Notification consumer failed; durable unresolved position retained")
		if app.Close(context.Background()) != nil {
			log.Fatal("Notification worker failed to join; terminating before dependency cleanup")
		}
		<-done
		log.Fatal("Notification consumer stopped; unresolved position retained")
	case <-app.ReminderErrors:
		log.Print("Notification Reminder consumer stopped; unresolved position retained")
		if app.Close(context.Background()) != nil {
			log.Fatal("Notification worker failed to join; terminating before dependency cleanup")
		}
		<-done
		log.Fatal("Notification runtime stopped after Reminder intake failure")
	case <-app.DigestErrors:
		log.Print("Notification Digest worker stopped unexpectedly")
		if app.Close(context.Background()) != nil {
			log.Fatal("Notification worker failed to join; terminating before dependency cleanup")
		}
		<-done
		log.Fatal("Notification runtime stopped after Digest worker failure")
	case <-app.EmailErrors:
		log.Print("Notification Email worker stopped unexpectedly")
		if app.Close(context.Background()) != nil {
			log.Fatal("Notification worker failed to join; terminating before dependency cleanup")
		}
		<-done
		log.Fatal("Notification runtime stopped after Email worker failure")
	case err = <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Print("Notification listener failed")
		}
	}
}

func validFollowSelection(getenv func(string) string, version int) bool {
	switch getenv("NOTIFICATION_SYNTHETIC_PREMIUM_MAIL") {
	case "", "false":
		if version == postgres.SyntheticMailVersion {
			return false
		}
	case "true":
		if version != postgres.SyntheticMailVersion || getenv("NOTIFICATION_ENABLE_EMAIL") == "true" {
			return false
		}
	default:
		return false
	}
	if postgres.SupportsPremium(version) && getenv("NOTIFICATION_ENABLE_DISCUSSION") != "true" {
		return false
	}
	switch getenv("NOTIFICATION_ENABLE_DISCUSSION") {
	case "", "false":
	case "true":
		if !postgres.SupportsCommunity(version) || getenv("NOTIFICATION_AUDIENCE_ADDRESS") == "" || getenv("NOTIFICATION_AUDIENCE_TLS_DIR") == "" {
			return false
		}
	default:
		return false
	}
	switch getenv("NOTIFICATION_ENABLE_FOLLOW") {
	case "", "false":
		return version != postgres.SocialSchemaVersion && !postgres.SupportsCommunity(version)
	case "true":
		return (version == postgres.SocialSchemaVersion || postgres.SupportsCommunity(version)) && getenv("NOTIFICATION_ENABLE_MODERATION") == "true" && getenv("NOTIFICATION_ENABLE_FEATURES") == "inbox,realtime" && getenv("KAFKA_TLS_ENABLED") == "true"
	default:
		return false
	}
}
