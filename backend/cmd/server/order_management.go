package main

import (
	"errors"
	"github.com/gin-gonic/gin"
	qrcode "github.com/skip2/go-qrcode"
	"gorm.io/gorm"
	"net/url"
	"os"
	"strings"
	"time"
)

type orderSummary struct {
	ID            string    `json:"id"`
	OrderNumber   string    `json:"orderNumber"`
	CustomerName  string    `json:"customerName"`
	TableLabel    string    `json:"tableLabel"`
	Status        string    `json:"status"`
	PaymentStatus string    `json:"paymentStatus"`
	Total         string    `json:"total"`
	CreatedAt     time.Time `json:"createdAt"`
}

func registerOrderManagement(api *gin.RouterGroup, db *gorm.DB) {
	api.GET("/tables/:id/qr", func(c *gin.Context) {
		if !idParam(c) {
			return
		}
		var rows []struct{ PublicCode string }
		if !respondDB(c, db.Raw("SELECT public_code FROM restaurant_tables WHERE id=?", c.Param("id")).Scan(&rows).Error) {
			return
		}
		if len(rows) == 0 {
			failure(c, 404, "NOT_FOUND", "Table not found")
			return
		}
		base := strings.TrimRight(os.Getenv("APP_ORIGIN"), "/")
		u, e := url.Parse(base)
		if e != nil || u.Host == "" {
			failure(c, 503, "NOT_CONFIGURED", "Application origin is not configured")
			return
		}
		data, e := qrcode.Encode(base+"/menu?table="+url.QueryEscape(rows[0].PublicCode), qrcode.Medium, 256)
		if e != nil {
			failure(c, 500, "INTERNAL_ERROR", "Unable to create QR")
			return
		}
		c.Data(200, "image/png", data)
	})
	api.GET("/orders", func(c *gin.Context) {
		var rows = []orderSummary{}
		q := db.Table("orders").Select("id,order_number,customer_name,table_label_snapshot AS table_label,status,payment_status,total_amount::text AS total,created_at")
		if s := c.Query("status"); s != "" {
			q = q.Where("status=?", s)
		}
		if s := strings.TrimSpace(c.Query("search")); s != "" {
			q = q.Where("order_number ILIKE ?", "%"+s+"%")
		}
		if t := c.Query("tableId"); t != "" {
			if !uuidValid(t) {
				failure(c, 400, "INVALID_QUERY", "Invalid table")
				return
			}
			q = q.Where("table_id=?", t)
		}
		if f := c.Query("from"); f != "" {
			if _, e := time.Parse("2006-01-02", f); e != nil {
				failure(c, 400, "INVALID_QUERY", "Invalid date")
				return
			}
			q = q.Where("created_at >= (?::date::timestamp AT TIME ZONE 'Asia/Jakarta')", f)
		}
		if to := c.Query("to"); to != "" {
			if _, e := time.Parse("2006-01-02", to); e != nil {
				failure(c, 400, "INVALID_QUERY", "Invalid date")
				return
			}
			q = q.Where("created_at < ((?::date + 1)::timestamp AT TIME ZONE 'Asia/Jakarta')", to)
		}
		page, e := number(c.DefaultQuery("page", "1"), 1, 1000000)
		if e != nil {
			failure(c, 400, "INVALID_QUERY", "Invalid page")
			return
		}
		limit, e := number(c.DefaultQuery("limit", "30"), 1, 100)
		if e != nil {
			failure(c, 400, "INVALID_QUERY", "Invalid limit")
			return
		}
		var total int64
		if !respondDB(c, q.Count(&total).Error) {
			return
		}
		if respondDB(c, q.Order("created_at DESC").Limit(limit).Offset((page-1)*limit).Scan(&rows).Error) {
			c.JSON(200, gin.H{"data": rows, "meta": gin.H{"page": page, "limit": limit, "total": total, "totalPages": (total + int64(limit) - 1) / int64(limit)}})
		}
	})
	api.GET("/orders/:id", func(c *gin.Context) {
		if !idParam(c) {
			return
		}
		var rows []orderSummary
		if !respondDB(c, db.Raw("SELECT id,order_number,customer_name,table_label_snapshot AS table_label,status,payment_status,total_amount::text AS total,created_at FROM orders WHERE id=?", c.Param("id")).Scan(&rows).Error) {
			return
		}
		if len(rows) == 0 {
			failure(c, 404, "NOT_FOUND", "Order not found")
			return
		}
		var items = []struct {
			Name      string  `json:"name"`
			Variant   *string `json:"variant"`
			Quantity  int     `json:"quantity"`
			Note      *string `json:"note"`
			UnitPrice string  `json:"unitPrice"`
			LineTotal string  `json:"lineTotal"`
		}{}
		var history = []struct {
			FromStatus *string   `json:"fromStatus"`
			ToStatus   string    `json:"toStatus"`
			CreatedAt  time.Time `json:"createdAt"`
		}{}
		if !respondDB(c, db.Raw("SELECT menu_item_name_snapshot AS name,variant_name_snapshot AS variant,quantity,note,unit_price::text,line_total::text FROM order_items WHERE order_id=?", c.Param("id")).Scan(&items).Error) {
			return
		}
		if respondDB(c, db.Raw("SELECT from_status,to_status,created_at FROM order_status_histories WHERE order_id=? ORDER BY created_at", c.Param("id")).Scan(&history).Error) {
			ok(c, gin.H{"order": rows[0], "items": items, "history": history})
		}
	})
	api.PATCH("/orders/:id/status", func(c *gin.Context) {
		if !idParam(c) {
			return
		}
		var req struct {
			Status string `json:"status"`
		}
		if c.ShouldBindJSON(&req) != nil {
			failure(c, 400, "INVALID_REQUEST", "Invalid status")
			return
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			var rows []struct{ Status, PaymentStatus string }
			if e := tx.Raw("SELECT status,payment_status FROM orders WHERE id=? FOR UPDATE", c.Param("id")).Scan(&rows).Error; e != nil {
				return e
			}
			if len(rows) == 0 {
				return businessError{"NOT_FOUND", "Order not found", 404}
			}
			old := rows[0].Status
			next := map[string]string{"PENDING": "CONFIRMED", "CONFIRMED": "PREPARING", "PREPARING": "READY", "READY": "COMPLETED"}
			cancel := req.Status == "CANCELLED" && rows[0].PaymentStatus == "UNPAID" && (old == "PENDING" || old == "CONFIRMED" || old == "PREPARING")
			if !cancel && (next[old] == "" || next[old] != req.Status || req.Status == "COMPLETED" && rows[0].PaymentStatus != "PAID") {
				return businessError{"INVALID_TRANSITION", "This status change is not allowed", 409}
			}
			if e := tx.Exec("UPDATE orders SET status=?,updated_at=now(),completed_at=CASE WHEN ?='COMPLETED' THEN now() ELSE completed_at END,cancelled_at=CASE WHEN ?='CANCELLED' THEN now() ELSE cancelled_at END WHERE id=?", req.Status, req.Status, req.Status, c.Param("id")).Error; e != nil {
				return e
			}
			id, e := newID()
			if e != nil {
				return e
			}
			return tx.Exec("INSERT INTO order_status_histories(id,order_id,from_status,to_status) VALUES (?,?,?,?)", id, c.Param("id"), old, req.Status).Error
		})
		if err != nil {
			var b businessError
			if errors.As(err, &b) {
				failure(c, b.status, b.code, b.message)
			} else {
				respondDB(c, err)
			}
			return
		}
		ok(c, gin.H{"status": req.Status})
	})
	api.PATCH("/orders/:id/payment", func(c *gin.Context) {
		if !idParam(c) {
			return
		}
		res := db.Exec("UPDATE orders SET payment_status='PAID',paid_at=now(),updated_at=now() WHERE id=? AND status='READY' AND payment_status='UNPAID'", c.Param("id"))
		if !respondDB(c, res.Error) {
			return
		}
		if res.RowsAffected == 0 {
			failure(c, 409, "INVALID_PAYMENT", "Only an unpaid ready order can be marked paid")
			return
		}
		ok(c, gin.H{"paymentStatus": "PAID"})
	})
	api.GET("/reports", func(c *gin.Context) {
		from := c.Query("from")
		to := c.Query("to")
		f, e := time.Parse("2006-01-02", from)
		if e != nil {
			failure(c, 400, "INVALID_QUERY", "Invalid start date")
			return
		}
		t, e := time.Parse("2006-01-02", to)
		if e != nil || t.Before(f) || t.Sub(f) > 366*24*time.Hour {
			failure(c, 400, "INVALID_QUERY", "Invalid date range")
			return
		}
		var metrics struct {
			TotalOrders     int    `json:"totalOrders"`
			CompletedOrders int    `json:"completedOrders"`
			CancelledOrders int    `json:"cancelledOrders"`
			Sales           string `json:"sales"`
		}
		where := "created_at >= (?::date::timestamp AT TIME ZONE 'Asia/Jakarta') AND created_at < ((?::date+1)::timestamp AT TIME ZONE 'Asia/Jakarta')"
		if !respondDB(c, db.Raw("SELECT count(*) AS total_orders,count(*) FILTER (WHERE status='COMPLETED' AND payment_status='PAID') AS completed_orders,count(*) FILTER (WHERE status='CANCELLED') AS cancelled_orders,COALESCE(sum(total_amount) FILTER (WHERE status='COMPLETED' AND payment_status='PAID'),0)::text AS sales FROM orders WHERE "+where, from, to).Scan(&metrics).Error) {
			return
		}
		var trend = []struct {
			Date  string `json:"date"`
			Sales string `json:"sales"`
		}{}
		var distribution = []struct {
			Status string `json:"status"`
			Count  int    `json:"count"`
		}{}
		if !respondDB(c, db.Raw("SELECT status,count(*) AS count FROM orders WHERE "+where+" GROUP BY status ORDER BY status", from, to).Scan(&distribution).Error) {
			return
		}
		var top = []struct {
			Name     string `json:"name"`
			Quantity int    `json:"quantity"`
		}{}
		if !respondDB(c, db.Raw("SELECT (created_at AT TIME ZONE 'Asia/Jakarta')::date::text AS date,sum(total_amount)::text AS sales FROM orders WHERE "+where+" AND status='COMPLETED' AND payment_status='PAID' GROUP BY 1 ORDER BY 1", from, to).Scan(&trend).Error) {
			return
		}
		if respondDB(c, db.Raw("SELECT oi.menu_item_name_snapshot AS name,sum(oi.quantity) AS quantity FROM order_items oi JOIN orders o ON o.id=oi.order_id WHERE o.created_at >= (?::date::timestamp AT TIME ZONE 'Asia/Jakarta') AND o.created_at < ((?::date+1)::timestamp AT TIME ZONE 'Asia/Jakarta') AND o.status='COMPLETED' AND o.payment_status='PAID' GROUP BY 1 ORDER BY 2 DESC LIMIT 5", from, to).Scan(&top).Error) {
			ok(c, gin.H{"metrics": metrics, "trend": trend, "topItems": top, "distribution": distribution})
		}
	})
}
