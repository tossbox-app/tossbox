package server

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/tossbox-app/tossbox/internal/signal"
)

// turnCredentials issues TURN REST API credentials (the scheme coturn
// calls use-auth-secret / static-auth-secret): username "expiry:id",
// password base64(HMAC-SHA1(secret, username)).
func turnCredentials(secret string, urls []string, ttl time.Duration, id string, now time.Time) *signal.TURN {
	user := fmt.Sprintf("%d:%s", now.Add(ttl).Unix(), id)
	m := hmac.New(sha1.New, []byte(secret))
	m.Write([]byte(user))
	return &signal.TURN{URLs: urls, Username: user, Credential: base64.StdEncoding.EncodeToString(m.Sum(nil)), TTL: int(ttl.Seconds())}
}
