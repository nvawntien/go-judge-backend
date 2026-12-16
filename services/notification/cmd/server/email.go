package main

import (
	"context"
	"crypto/tls"
	"errors"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
	notificationmail "go-judge-system/services/notification/internal/adapter/outbound/mail"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/container"
)

func validateEmailSelection(getenv func(string) string, version int) error {
	switch getenv("NOTIFICATION_ENABLE_EMAIL") {
	case "", "false":
		return nil
	case "true":
		if getenv("NOTIFICATION_ENABLE_FEATURES") == "inbox,realtime" && deliveryProfile(getenv, version) {
			return nil
		}
	}
	return errors.New("Notification Email requires Inbox/Realtime and the Delivery schema")
}

func enableEmail(ctx context.Context, app *container.App, pool *pgxpool.Pool, getenv func(string) string) error {
	smtp, err := notificationmail.LoadConfig(getenv)
	if err != nil {
		return err
	}
	identity, err := tls.LoadX509KeyPair(getenv("NOTIFICATION_EMAIL_TLS_CERT_FILE"), getenv("NOTIFICATION_EMAIL_TLS_KEY_FILE"))
	if err != nil {
		return err
	}
	authTarget := getenv("NOTIFICATION_EMAIL_AUTH_TARGET")
	authTLS, err := privateAuthorityTLS(authTarget, getenv("NOTIFICATION_EMAIL_AUTH_CA_FILE"), identity)
	if err != nil {
		return err
	}
	contestTarget := getenv("NOTIFICATION_EMAIL_CONTEST_TARGET")
	contestTLS, err := privateAuthorityTLS(contestTarget, getenv("NOTIFICATION_EMAIL_CONTEST_CA_FILE"), identity)
	if err != nil {
		return err
	}
	return app.EnableEmail(ctx, pool, smtp, authTarget, authTLS, contestTarget, contestTLS, func(error) {
		log.Print("Notification Email work did not complete")
	})
}

func enableSyntheticMail(ctx context.Context, app *container.App, pool *pgxpool.Pool, authority outbound.PremiumAuthority, getenv func(string) string) error {
	cfg, err := notificationmail.LoadConfig(getenv)
	if err != nil {
		return err
	}
	identity, err := tls.LoadX509KeyPair(getenv("NOTIFICATION_EMAIL_TLS_CERT_FILE"), getenv("NOTIFICATION_EMAIL_TLS_KEY_FILE"))
	if err != nil {
		return err
	}
	target := getenv("NOTIFICATION_EMAIL_AUTH_TARGET")
	authTLS, err := privateAuthorityTLS(target, getenv("NOTIFICATION_EMAIL_AUTH_CA_FILE"), identity)
	if err != nil {
		return err
	}
	return app.EnableSyntheticPremium(ctx, pool, authority, cfg, target, authTLS)
}
