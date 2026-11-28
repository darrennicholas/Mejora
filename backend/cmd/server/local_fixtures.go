package main

import (
	"fmt"
	"net"
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// registerLocalFixtures exposes seeded tracking tokens only to loopback clients
// when explicitly enabled for local development.
func registerLocalFixtures(router *gin.Engine, db *gorm.DB) {
	if os.Getenv("ENABLE_LOCAL_FIXTURES") != "true" {
		return
	}

	router.GET("/api/v1/local-fixtures/order-history", func(c *gin.Context) {
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsLoopback() {
			c.AbortWithStatus(404)
			return
		}

		keys := make([]string, 6)
		for i := range keys {
			keys[i] = fmt.Sprintf("50000000-0000-0000-0000-%012d", i+1)
		}
		var tokens []string
		if err := db.WithContext(c.Request.Context()).Raw(
			"SELECT tracking_token FROM orders WHERE idempotency_key IN (?,?,?,?,?,?) ORDER BY created_at DESC",
			keys[0], keys[1], keys[2], keys[3], keys[4], keys[5],
		).Scan(&tokens).Error; err != nil {
			failure(c, 500, "INTERNAL_ERROR", "Unable to load local order history")
			return
		}

		c.Header("Cache-Control", "no-store")
		c.JSON(200, gin.H{"data": tokens, "meta": gin.H{}})
	})
}
