package rediskey

import (
	"crypto/sha256"
	"fmt"
	"time"
)

const DefaultPrefix = "zelior"

func Session(prefix, sid string) string {
	return prefix + ":auth:session:" + sid
}

func LoginLimit(prefix, ip, account string, windowStart time.Time) (ipKey, accountKey string) {
	namespace := prefix + ":auth:login-limit:"
	return fmt.Sprintf("%sip:%x:%d", namespace, sha256.Sum256([]byte(ip)), windowStart.Unix()),
		fmt.Sprintf("%saccount:%x:%d", namespace, sha256.Sum256([]byte(account)), windowStart.Unix())
}
