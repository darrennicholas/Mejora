package main

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type categoryInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	SortOrder   int    `json:"sortOrder"`
	IsActive    *bool  `json:"isActive"`
}
type tableInput struct {
	Label    string `json:"label"`
	IsActive *bool  `json:"isActive"`
}
type variantInput struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	AdditionalPrice string `json:"additionalPrice"`
	SortOrder       int    `json:"sortOrder"`
	IsActive        *bool  `json:"isActive"`
}
type menuInput struct {
	Name        string         `json:"name"`
	Slug        string         `json:"slug"`
	CategoryID  string         `json:"categoryId"`
	Description string         `json:"description"`
	BasePrice   string         `json:"basePrice"`
	ImageURL    string         `json:"imageUrl"`
	IsAvailable *bool          `json:"isAvailable"`
	IsFeatured  *bool          `json:"isFeatured"`
	Variants    []variantInput `json:"variants"`
}

func boolDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func size(s string, min, max int) bool {
	n := utf8.RuneCountInString(strings.TrimSpace(s))
	return n >= min && n <= max
}
func registerManagement(api *gin.RouterGroup, db *gorm.DB) {
	api.GET("/categories", func(c *gin.Context) {
		var rows = []struct {
			ID          string  `json:"id"`
			Name        string  `json:"name"`
			Description *string `json:"description"`
			SortOrder   int     `json:"sortOrder"`
			IsActive    bool    `json:"isActive"`
			ItemCount   int     `json:"itemCount"`
		}{}
		if respondDB(c, db.Raw("SELECT c.id,c.name,c.description,c.sort_order,c.is_active,count(m.id) AS item_count FROM categories c LEFT JOIN menu_items m ON m.category_id=c.id AND m.deleted_at IS NULL GROUP BY c.id ORDER BY c.sort_order,c.name").Scan(&rows).Error) {
			ok(c, rows)
		}
	})
	categorySave := func(c *gin.Context) {
		var v categoryInput
		if c.ShouldBindJSON(&v) != nil || !size(v.Name, 2, 80) || !size(v.Description, 0, 300) || v.SortOrder < 0 {
			failure(c, 422, "VALIDATION_ERROR", "Invalid category fields")
			return
		}
		v.Name = strings.TrimSpace(v.Name)
		id := c.Param("id")
		if id == "" {
			id, _ = newID()
			if respondDB(c, db.Exec("INSERT INTO categories(id,name,name_key,description,sort_order,is_active) VALUES (?,?,?,?,?,?)", id, v.Name, strings.ToLower(v.Name), v.Description, v.SortOrder, boolDefault(v.IsActive, true)).Error) {
				c.JSON(201, gin.H{"data": gin.H{"id": id}, "meta": gin.H{}})
			}
			return
		}
		if !idParam(c) {
			return
		}
		res := db.Exec("UPDATE categories SET name=?,name_key=?,description=?,sort_order=?,is_active=COALESCE(?,is_active),updated_at=now() WHERE id=?", v.Name, strings.ToLower(v.Name), v.Description, v.SortOrder, v.IsActive, id)
		if respondDB(c, res.Error) {
			if res.RowsAffected == 0 {
				failure(c, 404, "NOT_FOUND", "Category not found")
				return
			}
			ok(c, gin.H{"id": id})
		}
	}
	api.POST("/categories", categorySave)
	api.PATCH("/categories/:id", categorySave)
	api.DELETE("/categories/:id", func(c *gin.Context) {
		if !idParam(c) {
			return
		}
		res := db.Exec("DELETE FROM categories WHERE id=?", c.Param("id"))
		if respondDB(c, res.Error) {
			if res.RowsAffected == 0 {
				failure(c, 404, "NOT_FOUND", "Category not found")
			} else {
				c.Status(204)
			}
		}
	})
	api.GET("/tables", func(c *gin.Context) {
		var rows = []struct {
			ID         string `json:"id"`
			Label      string `json:"label"`
			PublicCode string `json:"publicCode"`
			IsActive   bool   `json:"isActive"`
		}{}
		if respondDB(c, db.Raw("SELECT id,label,public_code,is_active FROM restaurant_tables ORDER BY label").Scan(&rows).Error) {
			ok(c, rows)
		}
	})
	tableSave := func(c *gin.Context) {
		var v tableInput
		if c.ShouldBindJSON(&v) != nil || !size(v.Label, 2, 50) {
			failure(c, 422, "VALIDATION_ERROR", "Invalid table label")
			return
		}
		v.Label = strings.TrimSpace(v.Label)
		id := c.Param("id")
		if id == "" {
			id, _ = newID()
			code, e := randomHex(8)
			if e != nil {
				failure(c, 500, "INTERNAL_ERROR", "Unable to create table")
				return
			}
			if respondDB(c, db.Exec("INSERT INTO restaurant_tables(id,label,public_code,is_active) VALUES (?,?,?,?)", id, v.Label, "TBL-"+strings.ToUpper(code), boolDefault(v.IsActive, true)).Error) {
				c.JSON(201, gin.H{"data": gin.H{"id": id}, "meta": gin.H{}})
			}
			return
		}
		if !idParam(c) {
			return
		}
		res := db.Exec("UPDATE restaurant_tables SET label=?,is_active=COALESCE(?,is_active),updated_at=now() WHERE id=?", v.Label, v.IsActive, id)
		if respondDB(c, res.Error) {
			if res.RowsAffected == 0 {
				failure(c, 404, "NOT_FOUND", "Table not found")
			} else {
				ok(c, gin.H{"id": id})
			}
		}
	}
	api.POST("/tables", tableSave)
	api.PATCH("/tables/:id", tableSave)
	api.DELETE("/tables/:id", func(c *gin.Context) {
		if !idParam(c) {
			return
		}
		res := db.Exec("DELETE FROM restaurant_tables WHERE id=?", c.Param("id"))
		if respondDB(c, res.Error) {
			if res.RowsAffected == 0 {
				failure(c, 404, "NOT_FOUND", "Table not found")
			} else {
				c.Status(204)
			}
		}
	})
	api.GET("/menu-items", func(c *gin.Context) {
		var rows = []struct {
			ID           string  `json:"id"`
			CategoryID   string  `json:"categoryId"`
			CategoryName string  `json:"categoryName"`
			Name         string  `json:"name"`
			Slug         string  `json:"slug"`
			Description  *string `json:"description"`
			BasePrice    string  `json:"basePrice"`
			ImageURL     *string `json:"imageUrl"`
			IsAvailable  bool    `json:"isAvailable"`
			IsFeatured   bool    `json:"isFeatured"`
		}{}
		if respondDB(c, db.Raw("SELECT m.id,m.category_id,c.name AS category_name,m.name,m.slug,m.description,m.base_price::text,m.image_url,m.is_available,m.is_featured FROM menu_items m JOIN categories c ON c.id=m.category_id WHERE m.deleted_at IS NULL ORDER BY m.name").Scan(&rows).Error) {
			ok(c, rows)
		}
	})
	api.GET("/menu-items/:id", func(c *gin.Context) {
		if !idParam(c) {
			return
		}
		var rows []struct {
			ID          string  `json:"id"`
			CategoryID  string  `json:"categoryId"`
			Name        string  `json:"name"`
			Slug        string  `json:"slug"`
			Description *string `json:"description"`
			BasePrice   string  `json:"basePrice"`
			ImageURL    *string `json:"imageUrl"`
			IsAvailable bool    `json:"isAvailable"`
			IsFeatured  bool    `json:"isFeatured"`
		}
		if !respondDB(c, db.Raw("SELECT id,category_id,name,slug,description,base_price::text,image_url,is_available,is_featured FROM menu_items WHERE id=? AND deleted_at IS NULL", c.Param("id")).Scan(&rows).Error) {
			return
		}
		if len(rows) == 0 {
			failure(c, 404, "NOT_FOUND", "Dish not found")
			return
		}
		var vars = []variantInput{}
		if respondDB(c, db.Raw("SELECT id,name,additional_price::text,sort_order,is_active FROM menu_item_variants WHERE menu_item_id=? AND is_active ORDER BY sort_order,name", c.Param("id")).Scan(&vars).Error) {
			ok(c, gin.H{"item": rows[0], "variants": vars})
		}
	})
	menuSave := func(c *gin.Context) {
		var v menuInput
		if c.ShouldBindJSON(&v) != nil {
			failure(c, 400, "INVALID_REQUEST", "Invalid dish")
			return
		}
		v.Name = strings.TrimSpace(v.Name)
		v.Slug = strings.TrimSpace(v.Slug)
		price, e := cents(v.BasePrice)
		validURL := true
		if v.ImageURL != "" {
			validURL = safeStoredImageURL(v.ImageURL)
			if !validURL {
				u, err := url.ParseRequestURI(v.ImageURL)
				validURL = err == nil && u.Scheme == "https" && u.Host != ""
			}
		}
		if !size(v.Name, 2, 120) || !size(v.Slug, 1, 160) || !slugPattern.MatchString(v.Slug) || !uuidValid(v.CategoryID) || !size(v.Description, 0, 1000) || e != nil || price <= 0 || !validURL || len(v.Variants) > 10 {
			failure(c, 422, "VALIDATION_ERROR", "Invalid dish fields")
			return
		}
		seen := map[string]bool{}
		for _, x := range v.Variants {
			key := strings.ToLower(strings.TrimSpace(x.Name))
			p, e := cents(x.AdditionalPrice)
			if !size(x.Name, 2, 60) || seen[key] || e != nil || p < 0 || x.SortOrder < 0 || x.ID != "" && !uuidValid(x.ID) {
				failure(c, 422, "VALIDATION_ERROR", "Invalid variants")
				return
			}
			seen[key] = true
		}
		isAvailable := boolDefault(v.IsAvailable, true)
		isFeatured := boolDefault(v.IsFeatured, false)
		id := c.Param("id")
		creating := id == ""
		if creating {
			id, _ = newID()
		} else if !idParam(c) {
			return
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			var count int64
			if e := tx.Raw("SELECT count(*) FROM categories WHERE id=? AND is_active", v.CategoryID).Scan(&count).Error; e != nil {
				return e
			}
			if count == 0 {
				return businessError{"VALIDATION_ERROR", "Select an active category", 422}
			}
			if creating {
				if e := tx.Exec("INSERT INTO menu_items(id,category_id,name,slug,description,base_price,image_url,is_available,is_featured) VALUES (?,?,?,?,?,?,?,?,?)", id, v.CategoryID, v.Name, v.Slug, v.Description, v.BasePrice, v.ImageURL, isAvailable, isFeatured).Error; e != nil {
					return e
				}
			} else {
				res := tx.Exec("UPDATE menu_items SET category_id=?,name=?,slug=?,description=?,base_price=?,image_url=?,is_available=COALESCE(?,is_available),is_featured=COALESCE(?,is_featured),updated_at=now() WHERE id=? AND deleted_at IS NULL", v.CategoryID, v.Name, v.Slug, v.Description, v.BasePrice, v.ImageURL, v.IsAvailable, v.IsFeatured, id)
				if res.Error != nil {
					return res.Error
				}
				if res.RowsAffected == 0 {
					return businessError{"NOT_FOUND", "Dish not found", 404}
				}
			}
			if e := tx.Exec("UPDATE menu_item_variants SET is_active=false,updated_at=now() WHERE menu_item_id=?", id).Error; e != nil {
				return e
			}
			for _, x := range v.Variants {
				if x.ID == "" {
					x.ID, _ = newID()
					if e := tx.Exec("INSERT INTO menu_item_variants(id,menu_item_id,name,name_key,additional_price,sort_order,is_active) VALUES (?,?,?,?,?,?,?)", x.ID, id, strings.TrimSpace(x.Name), strings.ToLower(strings.TrimSpace(x.Name)), x.AdditionalPrice, x.SortOrder, boolDefault(x.IsActive, true)).Error; e != nil {
						return e
					}
				} else {
					res := tx.Exec("UPDATE menu_item_variants SET name=?,name_key=?,additional_price=?,sort_order=?,is_active=?,updated_at=now() WHERE id=? AND menu_item_id=?", strings.TrimSpace(x.Name), strings.ToLower(strings.TrimSpace(x.Name)), x.AdditionalPrice, x.SortOrder, boolDefault(x.IsActive, true), x.ID, id)
					if res.Error != nil {
						return res.Error
					}
					if res.RowsAffected == 0 {
						return businessError{"VALIDATION_ERROR", "Variant does not belong to this dish", 422}
					}
				}
			}
			return nil
		})
		if err != nil {
			if b, ok := err.(businessError); ok {
				failure(c, b.status, b.code, b.message)
			} else {
				respondDB(c, err)
			}
			return
		}
		if creating {
			c.JSON(201, gin.H{"data": gin.H{"id": id}, "meta": gin.H{}})
		} else {
			ok(c, gin.H{"id": id})
		}
	}
	api.POST("/menu-items", menuSave)
	api.PATCH("/menu-items/:id", menuSave)
	api.DELETE("/menu-items/:id", func(c *gin.Context) {
		if !idParam(c) {
			return
		}
		res := db.Exec("UPDATE menu_items SET deleted_at=now(),updated_at=now() WHERE id=? AND deleted_at IS NULL", c.Param("id"))
		if respondDB(c, res.Error) {
			if res.RowsAffected == 0 {
				failure(c, 404, "NOT_FOUND", "Dish not found")
			} else {
				c.Status(204)
			}
		}
	})
	registerOrderManagement(api, db)
}

func safeStoredImageURL(value string) bool {
	const prefix = "/storage/menu/"
	if !strings.HasPrefix(value, prefix) {
		return false
	}
	name := strings.TrimPrefix(value, prefix)
	return name != "" && !strings.ContainsAny(name, `/\\`) && !strings.Contains(name, "..") && strings.HasSuffix(strings.ToLower(name), ".jpg")
}
