package process

import (
	"fmt"
	"strings"

	"github.com/redis/go-redis/v9"

	"git.danvics.com/danvics/soloclef/soloclef_worker/internal/valkeypassword"
)

// EnvRedisURL is the broker. It has no default on purpose: a worker that
// guessed an address could take work off the live queues from a dev build.
const EnvRedisURL = "SOLOCLEF_WORKER_REDIS_URL"

// EnvRedisPasswordFile names the file holding the broker's password, for
// the user "default" (internal/valkeypassword). Unset, the broker has no
// password and the URL is used as given.
const EnvRedisPasswordFile = "SOLOCLEF_WORKER_REDIS_PASSWORD_FILE"

// OpenRedis is the one broker connection this worker makes: the queues it
// consumes, its claims and its scheduled messages are all here.
func OpenRedis(getenv func(string) string) (*redis.Client, error) {
	url := strings.TrimSpace(getenv(EnvRedisURL))
	if url == "" {
		return nil, fmt.Errorf("%s is unset, and this worker guesses no broker", EnvRedisURL)
	}
	url, err := valkeypassword.Apply(EnvRedisURL, url, EnvRedisPasswordFile, getenv(EnvRedisPasswordFile))
	if err != nil {
		return nil, err
	}
	options, err := redis.ParseURL(url)
	if err != nil {
		// go-redis's errors name the part of the URL that is wrong (its
		// scheme, path or an option), never the password in it.
		return nil, fmt.Errorf("%s: %w", EnvRedisURL, err)
	}
	return redis.NewClient(options), nil
}
