package ratelimit

import "fmt"

// storagePrefix and namespace open every counter's key, so the counters are
// easy to find, and to clear, among the other keys in Valkey.
const storagePrefix = "LIMITS"

const namespace = "LIMITER"

// Key is the Valkey key a client's count for one path lives in, shared by
// every replica.
//
// The path is the request's own path, not the route template, so each
// notebook or document id is counted separately. The limit's parts end the
// key, so a change of limit starts fresh counts rather than reading old ones.
func Key(limit Limit, clientIP, path string) string {
	return fmt.Sprintf("%s:%s/%s/%s/%d/%d/%s",
		storagePrefix, namespace, clientIP, path, limit.Amount, limit.Multiples, limit.Granularity)
}
