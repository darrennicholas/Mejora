package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type limiter struct {
	sync.Mutex
	attempts map[string][]time.Time
}

func (l *limiter) allow(ip string) bool {
	l.Lock()
	defer l.Unlock()
	now := time.Now()
	for k, entries := range l.attempts {
		var recent []time.Time
		for _, t := range entries {
			if now.Sub(t) < 15*time.Minute {
				recent = append(recent, t)
			}
		}
		if len(recent) == 0 {
			delete(l.attempts, k)
		} else {
			l.attempts[k] = recent
		}
	}
	if len(l.attempts[ip]) >= 5 {
		return false
	}
	l.attempts[ip] = append(l.attempts[ip], now)
	return true
}
func (l *limiter) clear(ip string) {
	l.Lock()
	delete(l.attempts, ip)
	l.Unlock()
}
func sessionSignature(payload string) string {
	h := hmac.New(sha256.New, []byte(os.Getenv("SESSION_SECRET")))
	h.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
func validSession(c *gin.Context) bool {
	if len(os.Getenv("SESSION_SECRET")) < 32 || os.Getenv("OPERATOR_PASSWORD_HASH") == "" {
		return false
	}
	v, e := c.Cookie("mejora_session")
	if e != nil {
		return false
	}
	p := strings.Split(v, ".")
	if len(p) != 2 {
		return false
	}
	exp, e := strconv.ParseInt(p[0], 10, 64)
	return e == nil && time.Now().Unix() < exp && subtle.ConstantTimeCompare([]byte(sessionSignature(p[0])), []byte(p[1])) == 1
}
func sameOrigin(c *gin.Context) bool {
	origin := c.GetHeader("Origin")
	if origin == "" {
		return false
	}
	u, e := url.Parse(origin)
	if e != nil {
		return false
	}
	allowed := os.Getenv("APP_ORIGIN")
	return allowed != "" && strings.EqualFold(u.Scheme+"://"+u.Host, strings.TrimRight(allowed, "/"))
}
func managementRoutes(r *gin.Engine, db *gorm.DB) {
	limit := &limiter{attempts: map[string][]time.Time{}}
	api := r.Group("/api/v1/manage")
	api.POST("/session", func(c *gin.Context) {
		if !sameOrigin(c) {
			failure(c, 403, "FORBIDDEN", "Invalid origin")
			return
		}
		if !limit.allow(c.ClientIP()) {
			failure(c, 429, "RATE_LIMITED", "Too many attempts. Try again later")
			return
		}
		var req struct {
			Password string `json:"password"`
		}
		hash := os.Getenv("OPERATOR_PASSWORD_HASH")
		secret := os.Getenv("SESSION_SECRET")
		if len(secret) < 32 || hash == "" {
			failure(c, 503, "NOT_CONFIGURED", "Management access is not configured")
			return
		}
		if c.ShouldBindJSON(&req) != nil || len(req.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
			failure(c, 401, "UNAUTHORIZED", "Invalid password")
			return
		}
		limit.clear(c.ClientIP())
		exp := strconv.FormatInt(time.Now().Add(8*time.Hour).Unix(), 10)
		secure := true
		if os.Getenv("COOKIE_SECURE") == "false" {
			u, err := url.Parse(os.Getenv("APP_ORIGIN"))
			if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") {
				failure(c, 503, "NOT_CONFIGURED", "Insecure cookies are only allowed on localhost")
				return
			}
			secure = false
		}
		c.SetSameSite(http.SameSiteStrictMode)
		c.SetCookie("mejora_session", exp+"."+sessionSignature(exp), 8*3600, "/api/v1/manage", "", secure, true)
		c.JSON(200, gin.H{"data": gin.H{"authenticated": true}, "meta": gin.H{}})
	})
	api.Use(func(c *gin.Context) {
		if !validSession(c) {
			failure(c, 401, "UNAUTHORIZED", "Operator session required")
			c.Abort()
			return
		}
		if c.Request.Method != "GET" && !sameOrigin(c) {
			failure(c, 403, "FORBIDDEN", "Invalid origin")
			c.Abort()
			return
		}
		c.Next()
	})
	api.GET("/session", func(c *gin.Context) { c.JSON(200, gin.H{"data": gin.H{"authenticated": true}, "meta": gin.H{}}) })
	api.DELETE("/session", func(c *gin.Context) {
		c.SetSameSite(http.SameSiteStrictMode)
		c.SetCookie("mejora_session", "", -1, "/api/v1/manage", "", os.Getenv("COOKIE_SECURE") != "false", true)
		c.Status(204)
	})
	registerManagement(api, db)
}
func respondDB(c *gin.Context, err error) bool {
	if err == nil {
		return true
	}
	if strings.Contains(err.Error(), "23505") {
		failure(c, 409, "CONFLICT", "A record with this value already exists")
	} else if strings.Contains(err.Error(), "23503") {
		failure(c, 409, "CONFLICT", "This record is referenced and cannot be deleted")
	} else {
		failure(c, 500, "INTERNAL_ERROR", "Unable to complete request")
	}
	return false
}
func idParam(c *gin.Context) bool {
	if !uuidValid(c.Param("id")) {
		failure(c, 400, "INVALID_ID", "Invalid identifier")
		return false
	}
	return true
}
func ok(c *gin.Context, data any) { c.JSON(200, gin.H{"data": data, "meta": gin.H{}}) }
