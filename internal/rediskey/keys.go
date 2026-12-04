package rediskey

import (
	"crypto/sha256"
	"fmt"
	"time"
)

const DefaultPrefix = "zelior"

func CacheParameter(prefix, key string) string {
	return prefix + ":cache:parameter:" + key
}

func CacheDictionary(prefix, code string) string {
	return prefix + ":cache:dict:" + code
}

func Session(prefix, sid string) string {
	return prefix + ":auth:session:" + sid
}

func LoginLimit(prefix, ip, account string, windowStart time.Time) (ipKey, accountKey string) {
	namespace := prefix + ":auth:login-limit:"
	return fmt.Sprintf("%sip:%x:%d", namespace, sha256.Sum256([]byte(ip)), windowStart.Unix()),
		fmt.Sprintf("%saccount:%x:%d", namespace, sha256.Sum256([]byte(account)), windowStart.Unix())
}

func APILimitIP(prefix, ip string) string {
	return fmt.Sprintf("%s:api:limit:ip:%x", prefix, sha256.Sum256([]byte(ip)))
}

func APILimitUserRoute(prefix string, userID int64, method, route string) string {
	return fmt.Sprintf("%s:api:limit:user-route:%x", prefix, sha256.Sum256(fmt.Appendf(nil, "%d:%s:%s", userID, method, route)))
}
