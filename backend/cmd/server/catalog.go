package main

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/http"
	"strconv"
	"strings"
)

type category struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	SortOrder   int     `json:"sortOrder"`
}
type menuItem struct {
	ID           string  `json:"id"`
	CategoryID   string  `json:"categoryId"`
	CategoryName string  `json:"categoryName"`
	Name         string  `json:"name"`
	Slug         string  `json:"slug"`
	Description  *string `json:"description"`
	BasePrice    string  `json:"basePrice"`
	ImageURL     *string `json:"imageUrl"`
	IsFeatured   bool    `json:"isFeatured"`
}
type variant struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	AdditionalPrice string `json:"additionalPrice"`
}

func failure(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}
func catalogRoutes(r *gin.Engine, db *gorm.DB) {
	api := r.Group("/api/v1")
	api.GET("/categories", func(c *gin.Context) {
		var rows = []category{}
		if err := db.WithContext(c.Request.Context()).Raw("SELECT id, name, description, sort_order FROM categories WHERE is_active ORDER BY sort_order, name").Scan(&rows).Error; err != nil {
			failure(c, 500, "INTERNAL_ERROR", "Unable to load categories")
			return
		}
		c.JSON(200, gin.H{"data": rows, "meta": gin.H{}})
	})
	api.GET("/menu-items", func(c *gin.Context) {
		page, err := number(c.DefaultQuery("page", "1"), 1, 1000000)
		if err != nil {
			failure(c, 400, "INVALID_QUERY", "Invalid page")
			return
		}
		limit, err := number(c.DefaultQuery("limit", "12"), 1, 100)
		if err != nil {
			failure(c, 400, "INVALID_QUERY", "Invalid limit")
			return
		}
		sortBy := map[string]string{"name": "m.name ASC", "price_asc": "m.base_price ASC, m.name ASC", "price_desc": "m.base_price DESC, m.name ASC", "newest": "m.created_at DESC"}
		sort := c.DefaultQuery("sort", "name")
		order, ok := sortBy[sort]
		if !ok {
			failure(c, 400, "INVALID_QUERY", "Invalid sort")
			return
		}
		q := db.WithContext(c.Request.Context()).Table("menu_items m").Joins("JOIN categories c ON c.id = m.category_id").Where("m.deleted_at IS NULL AND m.is_available AND c.is_active")
		if s := strings.TrimSpace(c.Query("search")); s != "" {
			q = q.Where("m.name ILIKE ? OR COALESCE(m.description, '') ILIKE ?", "%"+s+"%", "%"+s+"%")
		}
		if id := c.Query("categoryId"); id != "" {
			if !uuidValid(id) {
				failure(c, 400, "INVALID_QUERY", "Invalid category")
				return
			}
			q = q.Where("m.category_id = ?", id)
		}
		if f := c.Query("featured"); f != "" {
			if f != "true" && f != "false" {
				failure(c, 400, "INVALID_QUERY", "Invalid featured filter")
				return
			}
			q = q.Where("m.is_featured = ?", f == "true")
		}
		var total int64
		if err := q.Count(&total).Error; err != nil {
			failure(c, 500, "INTERNAL_ERROR", "Unable to load menu")
			return
		}
		var items = []menuItem{}
		if err := q.Select("m.id, m.category_id, c.name AS category_name, m.name, m.slug, m.description, m.base_price::text AS base_price, m.image_url, m.is_featured").Order(order).Limit(limit).Offset((page - 1) * limit).Scan(&items).Error; err != nil {
			failure(c, 500, "INTERNAL_ERROR", "Unable to load menu")
			return
		}
		c.JSON(200, gin.H{"data": items, "meta": gin.H{"page": page, "limit": limit, "total": total, "totalPages": (total + int64(limit) - 1) / int64(limit)}})
	})
	api.GET("/menu-items/:slug", func(c *gin.Context) {
		var items []menuItem
		err := db.WithContext(c.Request.Context()).Raw("SELECT m.id,m.category_id,c.name AS category_name,m.name,m.slug,m.description,m.base_price::text AS base_price,m.image_url,m.is_featured FROM menu_items m JOIN categories c ON c.id=m.category_id WHERE m.slug=? AND m.deleted_at IS NULL AND m.is_available AND c.is_active", c.Param("slug")).Scan(&items).Error
		if err != nil {
			failure(c, 500, "INTERNAL_ERROR", "Unable to load menu item")
			return
		}
		if len(items) == 0 {
			failure(c, 404, "NOT_FOUND", "Menu item not found")
			return
		}
		var variants = []variant{}
		if err = db.WithContext(c.Request.Context()).Raw("SELECT id,name,additional_price::text AS additional_price FROM menu_item_variants WHERE menu_item_id=? AND is_active ORDER BY sort_order,name", items[0].ID).Scan(&variants).Error; err != nil {
			failure(c, 500, "INTERNAL_ERROR", "Unable to load menu item")
			return
		}
		c.JSON(200, gin.H{"data": gin.H{"item": items[0], "variants": variants}, "meta": gin.H{}})
	})
	api.GET("/tables/code/:code", func(c *gin.Context) {
		var rows []struct {
			ID         string `json:"id"`
			Label      string `json:"label"`
			PublicCode string `json:"publicCode"`
		}
		if err := db.WithContext(c.Request.Context()).Raw("SELECT id,label,public_code FROM restaurant_tables WHERE public_code=? AND is_active", c.Param("code")).Scan(&rows).Error; err != nil {
			failure(c, 500, "INTERNAL_ERROR", "Unable to load table")
			return
		}
		if len(rows) == 0 {
			failure(c, 404, "NOT_FOUND", "Table not found")
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": rows[0], "meta": gin.H{}})
	})
}
func number(s string, min, max int) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < min || n > max {
		return 0, strconv.ErrSyntax
	}
	return n, nil
}
func uuidValid(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if r != '-' {
				return false
			}
		} else if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}
