package pushdelivery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"git.danvics.com/danvics/soloclef/soloclef_celery/celery"
	"git.danvics.com/danvics/soloclef/soloclef_celery/produce"
	"git.danvics.com/danvics/soloclef/soloclef_celery/routing"
	"git.danvics.com/danvics/soloclef/soloclef_notify/apns"
	"git.danvics.com/danvics/soloclef/soloclef_notify/delivery"
	"git.danvics.com/danvics/soloclef/soloclef_notify/fcm"
	"git.danvics.com/danvics/soloclef/soloclef_notify/notify"

	"git.danvics.com/danvics/soloclef/soloclef_worker/internal/jobs"

	"git.danvics.com/danvics/soloclef/soloclef_notify/livechange"
)

// How delivery paces itself. These are decisions about the jobs, made once
// here with the reason, not deployment settings.
const (
	// A push the service did not take is tried five times in all, 30 s,
	// 1, 2 and 4 minutes apart: long enough for a rate limit or a short
	// outage to pass, short enough that a push still means "just now".
	attempts = 5
	backoff  = 30 * time.Second

	// A delivery is a few statements and a request or two per phone, each
	// bounded by its sender (ten seconds).
	deliverDeadline = 2 * time.Minute
)

// Producer is the publisher the notifier and the jobs queue with, on the
// deployment's default queue.
func Producer(rdb redis.UniversalClient, defaultQueue string) (produce.Producer, error) {
	if rdb == nil || defaultQueue == "" {
		return produce.Producer{}, errors.New("pushdelivery: no Redis client or no default queue")
	}
	replyTo, err := produce.NewID()
	if err != nil {
		return produce.Producer{}, err
	}
	return produce.Producer{
		Broker: Broker{Redis: rdb}, Routes: routing.Table{Default: defaultQueue},
		Origin: produce.Origin(), ReplyTo: replyTo,
	}, nil
}

// Notifier is the one notification step for this process: the worker's
// jobs and the indexer call it when work ends.
func Notifier(pool *pgxpool.Pool, publisher notify.Publisher, changes livechange.Publisher, log *slog.Logger) (*notify.Notifier, error) {
	notifier := &notify.Notifier{Database: pool, Publisher: publisher, Changes: changes, Log: log}
	return notifier, notifier.Check()
}

// Jobs is the delivery job for the job table: the real one, or, with push
// switched off, one that acknowledges each message and says why nothing was
// sent.
//
// The receipts check Expo needed (notifications.check_push_receipts) is
// gone with Expo: a message for it still queued when this worker starts is
// refused once as an unknown task and dropped (internal/jobs), which is
// right, since there is nothing left to check.
func Jobs(config Config, pool *pgxpool.Pool, rdb redis.UniversalClient, publisher delivery.Publisher, log *slog.Logger) ([]jobs.Job, error) {
	if !config.Enabled {
		off := func(_ context.Context, msg *celery.Message) error {
			log.Debug("push is switched off; nothing sent", "task", msg.Task, "setting", Enabled)
			return nil
		}
		return []jobs.Job{{Task: notify.DeliverTask, Deadline: deliverDeadline, Run: off}}, nil
	}
	sending := delivery.Sending{Origin: config.Origin}
	if config.FCMFile != "" {
		account, err := FCMAccount(config.FCMFile)
		if err != nil {
			return nil, err
		}
		google := fcm.New(account, log)
		if err := google.Check(); err != nil {
			return nil, err
		}
		sending.FCM = google
		log.Info("Android phones are pushed through Google's FCM directly", "project", account.ProjectID)
	} else {
		log.Warn("no Firebase service account is set (" + FCMServiceAccountFile + "): Android phones will not be pushed")
	}
	if config.APNs.Set() {
		apple, err := APNsClient(config.APNs, log)
		if err != nil {
			return nil, err
		}
		sending.APNs, sending.APNsEnvironment = apple, config.APNs.Environment
		log.Info("iPhones are pushed through Apple directly", "environment", config.APNs.Environment, "topic", config.APNs.Topic)
	} else {
		log.Warn("no APNs key is set (SOLOCLEF_WORKER_APNS_*): iPhones will not be pushed")
	}
	delivering := &delivery.Jobs{
		Database:  pool,
		Sending:   sending,
		Presence:  Presence{Redis: rdb},
		Publisher: publisher,
		Timing:    delivery.Timing{Attempts: attempts, Backoff: backoff},
		Log:       log,
	}
	if err := delivering.Check(); err != nil {
		return nil, fmt.Errorf("pushdelivery: %w", err)
	}
	return []jobs.Job{{Task: notify.DeliverTask, Deadline: deliverDeadline, Run: delivering.Deliver}}, nil
}

// APNsClient is Apple's sender for the settings: the key read and checked
// now, so a missing file or a key that is not Apple's stops the worker at
// start rather than failing every iPhone's push later.
func APNsClient(config APNsConfig, log *slog.Logger) (*apns.Client, error) {
	key, err := os.ReadFile(config.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", APNsKeyFile, err)
	}
	signer, err := apns.NewSigner(key, config.KeyID, config.TeamID)
	if err != nil {
		return nil, fmt.Errorf("%s, %s, %s: %w", APNsKeyFile, APNsKeyID, APNsTeamID, err)
	}
	address, err := apns.URLFor(config.Environment)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", APNsEnvironment, err)
	}
	client := &apns.Client{BaseURL: address, Topic: config.Topic, Signer: signer, HTTP: apns.NewHTTPClient(nil), Log: log}
	return client, client.Check()
}
