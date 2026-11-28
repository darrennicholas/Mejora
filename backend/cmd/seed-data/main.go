package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

//go:embed assets/*.jpg
var photoAssets embed.FS

type category struct {
	key, name, description string
	sort                   int
}
type variant struct {
	name  string
	extra int64
}
type dish struct {
	category, name, slug, description, photo string
	price                                    int64
	featured                                 bool
	variants                                 []variant
}
type line struct {
	slug     string
	quantity int
	note     string
}
type order struct {
	orderNumber, table, customer, status string
	age                                  time.Duration
	statuses                             []string
	lines                                []line
}

var categories = []category{
	{"rice-bowls", "Rice & Bowls", "Comforting Indonesian rice bowls, freshly prepared.", 1},
	{"grill-mains", "Grill & Mains", "Charcoal-kissed favourites and hearty mains.", 2},
	{"pasta-sides", "Pasta & Sides", "House-made comfort food for the table.", 3},
	{"sweet-treats", "Sweet Treats", "A little something sweet to finish.", 4},
	{"coffee-refreshments", "Coffee & Refreshments", "Coffee, tea and refreshing pours.", 5},
}

var dishes = []dish{
	{"rice-bowls", "Nasi Goreng Kemangi", "nasi-goreng", "Wok-fried rice with fragrant basil, egg and crisp shallots.", "nasi-goreng.jpg", 42000, true, []variant{{"Regular", 0}, {"Large", 10000}}},
	{"rice-bowls", "Beef Rendang Rice Bowl", "beef-rendang-rice-bowl", "Slow-cooked beef rendang with steamed rice and fresh cucumber.", "nasi-goreng.jpg", 58000, false, nil},
	{"rice-bowls", "Nasi Uduk Ayam", "nasi-uduk-ayam", "Coconut rice with golden fried chicken and house sambal.", "fried-chicken.jpg", 36000, false, nil},
	{"rice-bowls", "Mie Goreng Jawa", "mie-goreng-jawa", "Sweet soy noodles with vegetables, egg and spring onion.", "pasta.jpg", 39000, false, nil},
	{"rice-bowls", "Ayam Sambal Matah Bowl", "ayam-sambal-matah-bowl", "Grilled chicken, warm rice and bright Balinese sambal matah.", "fried-chicken.jpg", 48000, false, nil},
	{"grill-mains", "Smoky Beef Burger", "smoky-beef-burger", "Grilled beef, melted cheese and Mejora house sauce.", "burger.jpg", 72000, true, []variant{{"Single", 0}, {"Double", 25000}}},
	{"grill-mains", "Honey Glazed Chicken", "honey-glazed-chicken", "Tender grilled chicken glazed with honey and herbs.", "fried-chicken.jpg", 54000, false, nil},
	{"grill-mains", "Sate Ayam Madura", "sate-ayam-madura", "Char-grilled chicken skewers with peanut sauce and rice cakes.", "fried-chicken.jpg", 46000, false, nil},
	{"grill-mains", "Crispy Chicken Katsu", "crispy-chicken-katsu", "Panko-crusted chicken with steamed rice and katsu sauce.", "fried-chicken.jpg", 45000, false, nil},
	{"grill-mains", "Herb Grilled Chicken", "herb-grilled-chicken", "Juicy chicken with rosemary, roasted potatoes and greens.", "fried-chicken.jpg", 56000, false, nil},
	{"pasta-sides", "Creamy Truffle Pasta", "creamy-truffle-pasta", "Silky mushroom cream, parmesan and a touch of truffle.", "pasta.jpg", 68000, true, []variant{{"Regular", 0}, {"Large", 15000}}},
	{"pasta-sides", "Spaghetti Aglio Olio", "spaghetti-aglio-olio", "Garlic, olive oil, chilli and fresh parsley.", "pasta.jpg", 49000, false, nil},
	{"pasta-sides", "Lasagna Bolognese", "lasagna-bolognese", "Layers of slow-simmered beef, tomato and béchamel.", "pasta.jpg", 61000, false, nil},
	{"pasta-sides", "Pesto Chicken Penne", "pesto-chicken-penne", "Penne with basil pesto, grilled chicken and parmesan.", "pasta.jpg", 57000, false, nil},
	{"pasta-sides", "Garlic Parmesan Fettuccine", "garlic-parmesan-fettuccine", "Fettuccine tossed with roasted garlic and parmesan.", "pasta.jpg", 62000, false, nil},
	{"sweet-treats", "Berry Cheesecake", "berry-cheesecake", "Creamy baked cheesecake finished with seasonal berries.", "dessert.jpg", 38000, true, nil},
	{"sweet-treats", "Chocolate Lava Cake", "chocolate-lava-cake", "Warm chocolate cake with a soft centre and vanilla cream.", "dessert.jpg", 42000, false, nil},
	{"sweet-treats", "Pandan Panna Cotta", "pandan-panna-cotta", "Silky pandan cream with palm sugar syrup.", "dessert.jpg", 34000, false, nil},
	{"sweet-treats", "Tiramisu Cup", "tiramisu-cup", "Coffee-soaked sponge layered with mascarpone cream.", "dessert.jpg", 36000, false, nil},
	{"sweet-treats", "Caramel Banana Toast", "caramel-banana-toast", "Brioche toast with caramelised banana and cinnamon.", "dessert.jpg", 39000, false, nil},
	{"coffee-refreshments", "Es Teh Lemon", "es-teh", "Freshly brewed iced tea with lemon and a hint of honey.", "es-teh.jpg", 18000, true, []variant{{"Regular", 0}, {"Large", 7000}}},
	{"coffee-refreshments", "Kopi Susu Gula Aren", "kopi-susu-gula-aren", "Espresso, fresh milk and Indonesian palm sugar.", "es-teh.jpg", 28000, false, nil},
	{"coffee-refreshments", "Sparkling Lychee", "sparkling-lychee", "Lychee, citrus and sparkling water over ice.", "es-teh.jpg", 27000, false, nil},
	{"coffee-refreshments", "Matcha Latte", "matcha-latte", "Stone-ground matcha whisked with creamy milk.", "es-teh.jpg", 32000, false, []variant{{"Regular", 0}, {"Large", 8000}}},
	{"coffee-refreshments", "Cold Brew Citrus", "cold-brew-citrus", "Slow-steeped coffee brightened with orange peel.", "es-teh.jpg", 31000, false, nil},
}

var tables = []string{"Table 01", "Table 02", "Table 03", "Table 04", "Table 05"}

var orders = []order{
	{"MJR-824071", "Table 01", "Nadia Putri", "PENDING", -18 * time.Minute, []string{"PENDING"}, []line{{"nasi-goreng", 2, "Less spicy"}}},
	{"MJR-824072", "Table 02", "Dimas Aditya", "CONFIRMED", -42 * time.Minute, []string{"PENDING", "CONFIRMED"}, []line{{"sate-ayam-madura", 2, ""}}},
	{"MJR-824073", "Table 03", "Kirana Salsabila", "PREPARING", -95 * time.Minute, []string{"PENDING", "CONFIRMED", "PREPARING"}, []line{{"creamy-truffle-pasta", 1, ""}, {"es-teh", 1, "No ice"}}},
	{"MJR-824074", "Table 04", "Bima Nugraha", "READY", -2 * time.Hour, []string{"PENDING", "CONFIRMED", "PREPARING", "READY"}, []line{{"honey-glazed-chicken", 1, ""}}},
	{"MJR-824075", "Table 05", "Nara Prameswari", "COMPLETED", -72 * time.Hour, []string{"PENDING", "CONFIRMED", "PREPARING", "READY", "COMPLETED"}, []line{{"beef-rendang-rice-bowl", 1, ""}, {"es-teh", 2, ""}}},
	{"MJR-824076", "Table 01", "Farhan Rizky", "CANCELLED", -6 * time.Hour, []string{"PENDING", "CONFIRMED", "CANCELLED"}, []line{{"berry-cheesecake", 1, ""}}},
}

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}
	if err := publishPhotos(); err != nil {
		log.Fatal(err)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		log.Fatal("database connection failed")
	}
	if err = db.Transaction(populate); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Catalog ready: %d categories, %d dishes, %d tables, %d orders. Photos: storage/app/public/menu\n", len(categories), len(dishes), len(tables), len(orders))
}

func publishPhotos() error {
	entries, err := fs.ReadDir(photoAssets, "assets")
	if err != nil {
		return err
	}
	dir := filepath.Join("storage", "app", "public", "menu")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		target := filepath.Join(dir, entry.Name())
		if _, err := os.Stat(target); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		data, err := photoAssets.ReadFile(filepath.ToSlash(filepath.Join("assets", entry.Name())))
		if err != nil {
			return err
		}
		if err = os.WriteFile(target, data, 0644); err != nil {
			return err
		}
	}
	return nil
}

func populate(tx *gorm.DB) error {
	categoryIDs := make(map[string]string, len(categories))
	for _, c := range categories {
		id, err := randomID()
		if err != nil {
			return err
		}
		var saved string
		err = tx.Raw(`INSERT INTO categories (id,name,name_key,description,sort_order,is_active)
			VALUES (?,?,?,?,?,true) ON CONFLICT (name_key) DO UPDATE SET name=EXCLUDED.name,
			description=EXCLUDED.description,sort_order=EXCLUDED.sort_order,is_active=true,updated_at=now() RETURNING id`,
			id, c.name, c.key, c.description, c.sort).Row().Scan(&saved)
		if err != nil {
			return err
		}
		categoryIDs[c.key] = saved
	}

	dishIDs := make(map[string]string, len(dishes))
	prices := make(map[string]int64, len(dishes))
	names := make(map[string]string, len(dishes))
	for _, d := range dishes {
		id, err := randomID()
		if err != nil {
			return err
		}
		imageURL := "/storage/menu/" + d.photo
		var saved string
		err = tx.Raw(`INSERT INTO menu_items (id,category_id,name,slug,description,base_price,image_url,is_available,is_featured)
			VALUES (?,?,?,?,?,?,?,true,?) ON CONFLICT (slug) DO UPDATE SET category_id=EXCLUDED.category_id,
			name=EXCLUDED.name,description=EXCLUDED.description,base_price=EXCLUDED.base_price,
			image_url=EXCLUDED.image_url,is_available=true,is_featured=EXCLUDED.is_featured,deleted_at=NULL,updated_at=now() RETURNING id`,
			id, categoryIDs[d.category], d.name, d.slug, d.description, fmt.Sprintf("%d.00", d.price), imageURL, d.featured).Row().Scan(&saved)
		if err != nil {
			return err
		}
		dishIDs[d.slug], prices[d.slug], names[d.slug] = saved, d.price, d.name
		for i, v := range d.variants {
			if err := upsertVariant(tx, saved, v, i); err != nil {
				return err
			}
		}
	}
	if err := tx.Exec(`DELETE FROM categories WHERE name_key IN ('makanan','minuman')
		AND NOT EXISTS (SELECT 1 FROM menu_items WHERE menu_items.category_id=categories.id)`).Error; err != nil {
		return err
	}

	tableIDs := make(map[string]string, len(tables))
	for i, label := range tables {
		id, err := randomID()
		if err != nil {
			return err
		}
		var saved string
		code := fmt.Sprintf("TBL-MEJORA-%02d", i+1)
		err = tx.Raw(`INSERT INTO restaurant_tables (id,label,public_code,is_active) VALUES (?,?,?,true)
			ON CONFLICT (label) DO UPDATE SET public_code=EXCLUDED.public_code,is_active=true,updated_at=now() RETURNING id`,
			id, label, code).Row().Scan(&saved)
		if err != nil {
			return err
		}
		tableIDs[label] = saved
	}

	for i, o := range orders {
		var existing int64
		if err := tx.Raw("SELECT count(*) FROM orders WHERE idempotency_key=?", orderKey(i)).Scan(&existing).Error; err != nil {
			return err
		}
		if existing != 0 {
			continue
		}
		id, err := randomID()
		if err != nil {
			return err
		}
		token, err := randomHex(32)
		if err != nil {
			return err
		}
		created := time.Now().UTC().Add(o.age)
		lastEvent := created.Add(time.Duration(len(o.statuses)-1) * 8 * time.Minute)
		var paidAt, completedAt, cancelledAt any
		if o.status == "COMPLETED" {
			paidAt, completedAt = lastEvent.Add(-4*time.Minute), lastEvent
		}
		if o.status == "CANCELLED" {
			cancelledAt = lastEvent
		}
		total := int64(0)
		for _, l := range o.lines {
			total += prices[l.slug] * int64(l.quantity)
		}
		key := orderKey(i)
		if err := tx.Exec(`INSERT INTO orders (id,order_number,tracking_token,idempotency_key,table_id,table_label_snapshot,customer_name,status,payment_method,payment_status,subtotal_amount,total_amount,paid_at,completed_at,cancelled_at,created_at,updated_at)
			VALUES (?,?,?,?,?,?,?,?,'CASH',?,?,?,?,?,?,?,?)`, id, o.orderNumber, token, key, tableIDs[o.table], o.table, o.customer, o.status, paymentStatus(o.status), fmt.Sprintf("%d.00", total), fmt.Sprintf("%d.00", total), paidAt, completedAt, cancelledAt, created, lastEvent).Error; err != nil {
			return err
		}
		for _, l := range o.lines {
			lineID, err := randomID()
			if err != nil {
				return err
			}
			amount := prices[l.slug] * int64(l.quantity)
			if err := tx.Exec(`INSERT INTO order_items (id,order_id,menu_item_id,menu_item_name_snapshot,quantity,note,unit_price,line_total)
				VALUES (?,?,?,?,?,?,?,?)`, lineID, id, dishIDs[l.slug], names[l.slug], l.quantity, l.note, fmt.Sprintf("%d.00", prices[l.slug]), fmt.Sprintf("%d.00", amount)).Error; err != nil {
				return err
			}
		}
		for j, status := range o.statuses {
			historyID, err := randomID()
			if err != nil {
				return err
			}
			var from any
			if j > 0 {
				from = o.statuses[j-1]
			}
			at := created.Add(time.Duration(j) * 8 * time.Minute)
			if err := tx.Exec(`INSERT INTO order_status_histories (id,order_id,from_status,to_status,created_at) VALUES (?,?,?,?,?)`, historyID, id, from, status, at).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func upsertVariant(tx *gorm.DB, itemID string, v variant, sort int) error {
	id, err := randomID()
	if err != nil {
		return err
	}
	nameKey := strings.ToLower(v.name)
	var saved string
	return tx.Raw(`INSERT INTO menu_item_variants (id,menu_item_id,name,name_key,additional_price,sort_order,is_active)
		VALUES (?,?,?,?,?,?,true) ON CONFLICT (menu_item_id,name_key) WHERE is_active DO UPDATE SET
		additional_price=EXCLUDED.additional_price,sort_order=EXCLUDED.sort_order,updated_at=now() RETURNING id`,
		id, itemID, v.name, nameKey, fmt.Sprintf("%d.00", v.extra), sort).Row().Scan(&saved)
}

func paymentStatus(status string) string {
	if status == "COMPLETED" {
		return "PAID"
	}
	return "UNPAID"
}

func orderKey(i int) string { return fmt.Sprintf("50000000-0000-0000-0000-%012d", i+1) }

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func randomID() (string, error) {
	b, err := randomHex(16)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%s-%s-%s-%s", b[:8], b[8:12], b[12:16], b[16:20], b[20:]), nil
}
