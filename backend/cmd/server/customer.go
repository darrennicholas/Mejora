package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type orderLineInput struct {
	MenuItemID string  `json:"menuItemId"`
	VariantID  *string `json:"variantId"`
	Quantity   int     `json:"quantity"`
	Note       string  `json:"note"`
}
type orderInput struct {
	IdempotencyKey  string           `json:"idempotencyKey"`
	CustomerName    string           `json:"customerName"`
	TablePublicCode string           `json:"tablePublicCode"`
	ExpectedTotal   string           `json:"expectedTotal"`
	Items           []orderLineInput `json:"items"`
}
type orderResult struct {
	ID            string  `json:"id"`
	OrderNumber   string  `json:"orderNumber"`
	TrackingToken string  `json:"trackingToken"`
	RequestHash   *string `json:"-"`
}
type priceChanged struct{ total string }

func (e priceChanged) Error() string { return "Prices have changed. Please review your cart" }

type businessError struct {
	code, message string
	status        int
}

func (e businessError) Error() string { return e.message }
func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func newID() (string, error) {
	s, e := randomHex(16)
	if e != nil {
		return "", e
	}
	return s[:8] + "-" + s[8:12] + "-4" + s[13:16] + "-a" + s[17:20] + "-" + s[20:], nil
}
func cents(s string) (int64, error) {
	p := strings.Split(s, ".")
	if len(p) > 2 || len(p) == 0 || len(p[0]) == 0 || len(p[0]) > 10 {
		return 0, errors.New("invalid amount")
	}
	if len(p) == 1 {
		p = append(p, "00")
	}
	if len(p[1]) == 1 {
		p[1] += "0"
	}
	if len(p[1]) != 2 {
		return 0, errors.New("invalid amount")
	}
	for _, c := range p[0] + p[1] {
		if c < '0' || c > '9' {
			return 0, errors.New("invalid amount")
		}
	}
	n, e := strconv.ParseInt(p[0]+p[1], 10, 64)
	return n, e
}
func amount(n int64) string { return fmt.Sprintf("%d.%02d", n/100, n%100) }
func customerRoutes(r *gin.Engine, db *gorm.DB) {
	api := r.Group("/api/v1")
	api.GET("/tables", func(c *gin.Context) {
		var rows = []struct {
			Label      string `json:"label"`
			PublicCode string `json:"publicCode"`
		}{}
		if db.WithContext(c).Raw("SELECT label,public_code FROM restaurant_tables WHERE is_active ORDER BY label").Scan(&rows).Error != nil {
			failure(c, 500, "INTERNAL_ERROR", "Unable to load tables")
			return
		}
		c.JSON(200, gin.H{"data": rows, "meta": gin.H{}})
	})
	api.POST("/orders", func(c *gin.Context) {
		var in orderInput
		if err := c.ShouldBindJSON(&in); err != nil {
			failure(c, 400, "INVALID_REQUEST", "Invalid order")
			return
		}
		in.CustomerName = strings.TrimSpace(in.CustomerName)
		n := utf8.RuneCountInString(in.CustomerName)
		if !uuidValid(in.IdempotencyKey) || n < 2 || n > 80 || len(in.Items) < 1 || len(in.Items) > 30 || len(in.TablePublicCode) > 48 {
			failure(c, 422, "VALIDATION_ERROR", "Check your name, table and order items")
			return
		}
		var expected int64
		if in.ExpectedTotal != "" {
			var err error
			expected, err = cents(in.ExpectedTotal)
			if err != nil {
				failure(c, 422, "VALIDATION_ERROR", "Invalid expected total")
				return
			}
		}
		for i := range in.Items {
			l := &in.Items[i]
			l.Note = strings.TrimSpace(l.Note)
			if !uuidValid(l.MenuItemID) || l.VariantID != nil && !uuidValid(*l.VariantID) || l.Quantity < 1 || l.Quantity > 20 || utf8.RuneCountInString(l.Note) > 200 {
				failure(c, 422, "VALIDATION_ERROR", "Invalid order item")
				return
			}
		}
		raw, _ := json.Marshal(in)
		hash := sha256.Sum256(raw)
		requestHash := hex.EncodeToString(hash[:])
		var result orderResult
		created := false
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", in.IdempotencyKey).Error; e != nil {
				return e
			}
			var existing []orderResult
			if e := tx.Raw("SELECT id,order_number,tracking_token,request_hash FROM orders WHERE idempotency_key=?", in.IdempotencyKey).Scan(&existing).Error; e != nil {
				return e
			}
			if len(existing) > 0 {
				if existing[0].RequestHash == nil || *existing[0].RequestHash != requestHash {
					return businessError{"IDEMPOTENCY_CONFLICT", "This key was used for another order", 409}
				}
				result = existing[0]
				return nil
			}
			var table []struct{ ID, Label string }
			if e := tx.Raw("SELECT id,label FROM restaurant_tables WHERE public_code=? AND is_active FOR SHARE", in.TablePublicCode).Scan(&table).Error; e != nil {
				return e
			}
			if len(table) == 0 {
				return businessError{"INVALID_TABLE", "Please select an active table", 422}
			}
			type snapshot struct {
				itemID      string
				variantID   *string
				name        string
				variantName *string
				unit        int64
				quantity    int
				note        string
			}
			lines := make([]snapshot, 0, len(in.Items))
			var total int64
			for _, l := range in.Items {
				var found []struct {
					ID, Name, Price string
					VariantCount    int
				}
				if e := tx.Raw("SELECT m.id,m.name,m.base_price::text AS price,(SELECT count(*) FROM menu_item_variants v WHERE v.menu_item_id=m.id AND v.is_active) AS variant_count FROM menu_items m JOIN categories c ON c.id=m.category_id WHERE m.id=? AND m.deleted_at IS NULL AND m.is_available AND c.is_active FOR SHARE OF m,c", l.MenuItemID).Scan(&found).Error; e != nil {
					return e
				}
				if len(found) == 0 {
					return businessError{"ITEM_UNAVAILABLE", "A dish is no longer available", 422}
				}
				unit, e := cents(found[0].Price)
				if e != nil {
					return e
				}
				var vn *string
				if found[0].VariantCount > 0 && l.VariantID == nil || found[0].VariantCount == 0 && l.VariantID != nil {
					return businessError{"INVALID_VARIANT", "Please select an available variant", 422}
				}
				if l.VariantID != nil {
					var vs []struct{ Name, Price string }
					if e := tx.Raw("SELECT name,additional_price::text AS price FROM menu_item_variants WHERE id=? AND menu_item_id=? AND is_active FOR SHARE", *l.VariantID, l.MenuItemID).Scan(&vs).Error; e != nil {
						return e
					}
					if len(vs) == 0 {
						return businessError{"INVALID_VARIANT", "A variant is no longer available", 422}
					}
					add, e := cents(vs[0].Price)
					if e != nil {
						return e
					}
					unit += add
					vn = &vs[0].Name
				}
				total += unit * int64(l.Quantity)
				if total > 999999999999 {
					return businessError{"VALIDATION_ERROR", "Order total exceeds the limit", 422}
				}
				lines = append(lines, snapshot{l.MenuItemID, l.VariantID, found[0].Name, vn, unit, l.Quantity, l.Note})
			}
			if in.ExpectedTotal != "" && total != expected {
				return priceChanged{amount(total)}
			}
			id, e := newID()
			if e != nil {
				return e
			}
			token, e := randomHex(32)
			if e != nil {
				return e
			}
			inserted := false
			for attempt := 0; attempt < 5; attempt++ {
				point := fmt.Sprintf("order_number_%d", attempt)
				if e := tx.SavePoint(point).Error; e != nil {
					return e
				}
				ref, e := randomHex(10)
				if e != nil {
					return e
				}
				result = orderResult{ID: id, OrderNumber: "MJR-" + strings.ToUpper(ref), TrackingToken: token}
				e = tx.Exec("INSERT INTO orders (id,order_number,tracking_token,idempotency_key,request_hash,table_id,table_label_snapshot,customer_name,status,payment_method,payment_status,subtotal_amount,total_amount) VALUES (?,?,?,?,?,?,?,?,'PENDING','CASH','UNPAID',?,?)", id, result.OrderNumber, token, in.IdempotencyKey, requestHash, table[0].ID, table[0].Label, in.CustomerName, amount(total), amount(total)).Error
				if e == nil {
					inserted = true
					break
				}
				if !strings.Contains(e.Error(), "23505") {
					return e
				}
				if e = tx.RollbackTo(point).Error; e != nil {
					return e
				}
				var collision bool
				if queryErr := tx.Raw("SELECT EXISTS (SELECT 1 FROM orders WHERE order_number=?)", result.OrderNumber).Scan(&collision).Error; queryErr != nil {
					return queryErr
				}
				if !collision || attempt == 4 {
					return e
				}
			}
			if !inserted {
				return errors.New("unable to generate a unique order number")
			}
			for _, l := range lines {
				lid, e := newID()
				if e != nil {
					return e
				}
				if e = tx.Exec("INSERT INTO order_items(id,order_id,menu_item_id,variant_id,menu_item_name_snapshot,variant_name_snapshot,unit_price,quantity,note,line_total) VALUES (?,?,?,?,?,?,?,?,?,?)", lid, id, l.itemID, l.variantID, l.name, l.variantName, amount(l.unit), l.quantity, l.note, amount(l.unit*int64(l.quantity))).Error; e != nil {
					return e
				}
			}
			hid, e := newID()
			if e != nil {
				return e
			}
			if e = tx.Exec("INSERT INTO order_status_histories(id,order_id,to_status) VALUES (?,?,'PENDING')", hid, id).Error; e != nil {
				return e
			}
			created = true
			return nil
		})
		if err != nil {
			var changed priceChanged
			if errors.As(err, &changed) {
				c.JSON(409, gin.H{"error": gin.H{"code": "PRICE_CHANGED", "message": changed.Error(), "updatedTotal": changed.total}})
				return
			}
			var b businessError
			if errors.As(err, &b) {
				failure(c, b.status, b.code, b.message)
			} else {
				failure(c, 500, "INTERNAL_ERROR", "Unable to place order")
			}
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		c.JSON(status, gin.H{"data": result, "meta": gin.H{}})
	})
	api.GET("/orders/track/:token", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Referrer-Policy", "no-referrer")
		token := c.Param("token")
		if len(token) != 64 {
			failure(c, 404, "NOT_FOUND", "Order not found")
			return
		}
		var rows []struct {
			ID            string `json:"-"`
			OrderNumber   string `json:"orderNumber"`
			CustomerName  string `json:"customerName"`
			TableLabel    string `json:"tableLabel"`
			Status        string `json:"status"`
			PaymentStatus string `json:"paymentStatus"`
			Total         string `json:"total"`
			CreatedAt     string `json:"createdAt"`
		}
		if err := db.WithContext(c.Request.Context()).Raw("SELECT id,order_number,customer_name,table_label_snapshot AS table_label,status,payment_status,total_amount::text AS total,created_at FROM orders WHERE tracking_token=?", token).Scan(&rows).Error; err != nil {
			failure(c, 500, "INTERNAL_ERROR", "Unable to load order")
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
			ImageURL  *string `json:"imageUrl"`
		}{}
		var history = []struct {
			ToStatus  string `json:"toStatus"`
			CreatedAt string `json:"createdAt"`
		}{}
		if db.Raw("SELECT oi.menu_item_name_snapshot AS name,oi.variant_name_snapshot AS variant,oi.quantity,oi.note,oi.unit_price::text,oi.line_total::text,mi.image_url FROM order_items oi LEFT JOIN menu_items mi ON mi.id=oi.menu_item_id WHERE oi.order_id=?", rows[0].ID).Scan(&items).Error != nil || db.Raw("SELECT to_status,created_at FROM order_status_histories WHERE order_id=? ORDER BY created_at", rows[0].ID).Scan(&history).Error != nil {
			failure(c, 500, "INTERNAL_ERROR", "Unable to load order")
			return
		}
		c.JSON(200, gin.H{"data": gin.H{"order": rows[0], "items": items, "history": history}, "meta": gin.H{}})
	})
}
