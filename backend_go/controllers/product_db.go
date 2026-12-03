package controllers

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"go-fiber-api/models"
	"go-fiber-api/types"
)

var unsafeFilenameRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func ensureProductUploadsDir() (string, error) {
	dir := filepath.Join(".", "uploads", "products")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return dir, nil
}

func saveDataURLImage(dataURL string) (string, error) {
	// Format: data:image/png;base64,iVBOR...
	commaIdx := strings.Index(dataURL, ",")
	if commaIdx == -1 {
		return "", fmt.Errorf("invalid data URL")
	}
	header := strings.ToLower(dataURL[:commaIdx])
	payload := dataURL[commaIdx+1:]

	ext := ".png"
	switch {
	case strings.Contains(header, "image/jpeg"), strings.Contains(header, "image/jpg"):
		ext = ".jpg"
	case strings.Contains(header, "image/webp"):
		ext = ".webp"
	case strings.Contains(header, "image/gif"):
		ext = ".gif"
	case strings.Contains(header, "image/svg"):
		ext = ".svg"
	}

	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return "", err
	}

	dir, err := ensureProductUploadsDir()
	if err != nil {
		return "", err
	}

	filename := fmt.Sprintf("product_%d%s", time.Now().UnixNano(), ext)
	fullPath := filepath.Join(dir, filename)
	if err := os.WriteFile(fullPath, raw, 0644); err != nil {
		return "", err
	}

	return "/uploads/products/" + filename, nil
}

func resolveIncomingThumbnail(c *fiber.Ctx, rawThumbnail string) (string, error) {
	// 1. Check multipart file upload under "thumbnail" or "image"
	fileHeader, err := c.FormFile("thumbnail")
	if err != nil || fileHeader == nil {
		fileHeader, err = c.FormFile("image")
	}
	if err == nil && fileHeader != nil {
		dir, dirErr := ensureProductUploadsDir()
		if dirErr != nil {
			return "", dirErr
		}
		cleanBase := unsafeFilenameRe.ReplaceAllString(filepath.Base(fileHeader.Filename), "_")
		if cleanBase == "" || cleanBase == "." {
			cleanBase = "image.png"
		}
		filename := fmt.Sprintf("%d_%s", time.Now().UnixNano(), cleanBase)
		fullPath := filepath.Join(dir, filename)
		if saveErr := c.SaveFile(fileHeader, fullPath); saveErr != nil {
			return "", saveErr
		}
		return "/uploads/products/" + filename, nil
	}

	// 2. Check base64 data URL from JSON/form field
	trimmed := strings.TrimSpace(rawThumbnail)
	if strings.HasPrefix(strings.ToLower(trimmed), "data:image/") {
		return saveDataURLImage(trimmed)
	}

	// 3. Return URL as-is (http/https or relative /uploads/...)
	return trimmed, nil
}

var (
	mu       sync.RWMutex
	products = map[int]types.Product{
		1: {ID: 1, Name: "Mechanical Keyboard", Price: 49.99, InStock: true},
		2: {ID: 2, Name: "Wireless Mouse", Price: 19.99, InStock: true},
		3: {ID: 3, Name: "27\" Monitor", Price: 199.00, InStock: false},
	}
	nextID = 4
)

func ListProductsDB(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var products []models.Product

		// Query params
		q := strings.TrimSpace(c.Query("q", ""))
		status := strings.ToLower(strings.TrimSpace(c.Query("status", "")))
		println("Search query:", q)
		page := c.QueryInt("page", 1)
		limit := c.QueryInt("limit", 20)

		// Clamp values
		if page < 1 {
			page = 1
		}
		if limit < 1 || limit > 100 {
			limit = 20
		}
		offset := (page - 1) * limit

		// Build query
		tx := db.Model(&models.Product{})
		if q != "" {
			like := "%" + strings.ToLower(q) + "%"
			tx = tx.Where("LOWER(name) LIKE ? OR LOWER(category) LIKE ? OR LOWER(description) LIKE ?", like, like, like)
		}
		if status == "pending" || status == "active" || status == "rejected" {
			tx = tx.Where("LOWER(status) = ?", status)
		}

		// Count total records
		var total int64
		if err := tx.Count(&total).Error; err != nil {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to count products",
			})
		}

		// Apply pagination and fetch results (pending & newest first)
		if err := tx.Order("CASE WHEN status = 'pending' THEN 0 ELSE 1 END, id DESC").Limit(limit).Offset(offset).Find(&products).Error; err != nil {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to retrieve products",
			})
		}

		totalPages := int((total + int64(limit) - 1) / int64(limit))
		if totalPages < 1 {
			totalPages = 1
		}

		// Response
		return c.JSON(fiber.Map{
			"success":     true,
			"count":       len(products),
			"total":       total,
			"page":        page,
			"limit":       limit,
			"total_pages": totalPages,
			"data":        products,
		})
	}
}

// GET /api/product  -> list (with optional ?q= and pagination)
func ListProductsDB1(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var items []models.Product

		// optional filters
		q := c.Query("q")
		println("Search query:", q)
		page, limit := c.QueryInt("page", 1), c.QueryInt("limit", 20)
		if page < 1 {
			page = 1
		}
		if limit < 1 || limit > 100 {
			limit = 20
		}
		offset := (page - 1) * limit

		tx := db.Model(&models.Product{})
		if q != "" {
			tx = tx.Where("name ILIKE ?", "%"+q+"%")
		}

		if err := tx.Order("id ASC").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
			return c.Status(500).JSON(fiber.Map{"error": "db error"})
		}
		return c.JSON(items)
	}
}

func ListProductsDB2(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var products []models.Product

		if err := db.Find(&products).Error; err != nil {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to retrieve products",
			})
		}

		return c.JSON(fiber.Map{
			"success": true,
			"count":   len(products),
			"data":    products,
		})
	}
}

// GET /api/product/:id -> detail
func GetProductByIDDB(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, err := strconv.Atoi(c.Params("id"))
		if err != nil || id < 1 {
			return c.Status(400).JSON(fiber.Map{"error": "invalid id"})
		}
		var p models.Product

		if err := db.First(&p, id).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return c.Status(404).JSON(fiber.Map{"error": "product not found"})
			}
			return c.Status(500).JSON(fiber.Map{"error": "db error"})
		}
		return c.JSON(p)
	}
}

// CreateProductDB returns a Fiber handler that creates a product in DB.
// Supports both application/json and multipart/form-data (with image file upload).
func CreateProductDB(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var (
			name        string
			price       float64
			inStock     = true
			stock       = 10
			category    = "accessories"
			description string
			rawThumb    string
			status      = "pending"
		)

		contentType := strings.ToLower(c.Get("Content-Type"))
		if strings.HasPrefix(contentType, "multipart/form-data") {
			name = strings.TrimSpace(c.FormValue("name"))
			parsedPrice, err := strconv.ParseFloat(strings.TrimSpace(c.FormValue("price")), 64)
			if err != nil {
				return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": "valid price required"})
			}
			price = parsedPrice

			if rawInStock := strings.TrimSpace(c.FormValue("in_stock")); rawInStock != "" {
				if parsedBool, err := strconv.ParseBool(rawInStock); err == nil {
					inStock = parsedBool
				}
			}
			if rawStock := strings.TrimSpace(c.FormValue("stock")); rawStock != "" {
				if parsedStock, err := strconv.Atoi(rawStock); err == nil && parsedStock >= 0 {
					stock = parsedStock
				}
			}
			if cat := strings.TrimSpace(c.FormValue("category")); cat != "" {
				category = cat
			}
			description = strings.TrimSpace(c.FormValue("description"))
			rawThumb = strings.TrimSpace(c.FormValue("thumbnail"))
			if rawThumb == "" {
				rawThumb = strings.TrimSpace(c.FormValue("image"))
			}
			if st := strings.ToLower(strings.TrimSpace(c.FormValue("status"))); st != "" {
				status = st
			}
		} else {
			var in types.ProductInput
			if err := c.BodyParser(&in); err != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
			}
			name = strings.TrimSpace(in.Name)
			price = in.Price
			if in.InStock != nil {
				inStock = *in.InStock
			}
			if in.Stock != nil && *in.Stock >= 0 {
				stock = *in.Stock
			}
			if strings.TrimSpace(in.Category) != "" {
				category = strings.TrimSpace(in.Category)
			}
			description = strings.TrimSpace(in.Description)
			rawThumb = strings.TrimSpace(in.Thumbnail)
			if rawThumb == "" {
				rawThumb = strings.TrimSpace(in.Image)
			}
			if st := strings.ToLower(strings.TrimSpace(in.Status)); st != "" {
				status = st
			}
		}

		if name == "" || price < 0 {
			return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": "name required, price >= 0"})
		}

		// Prevent duplicate products with the same name (case-insensitive)
		var existingCount int64
		if err := db.Model(&models.Product{}).
			Where("LOWER(TRIM(name)) = ?", strings.ToLower(name)).
			Count(&existingCount).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "db error"})
		}
		if existingCount > 0 {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"error": fmt.Sprintf("Product \"%s\" already exists", name),
			})
		}

		thumbnailPath, err := resolveIncomingThumbnail(c, rawThumb)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "failed to save product image"})
		}

		p := models.Product{
			Name:        name,
			Price:       price,
			InStock:     inStock,
			Stock:       stock,
			Category:    category,
			Description: description,
			Thumbnail:   thumbnailPath,
			Status:      status,
		}

		if err := db.Create(&p).Error; err != nil {
			return c.Status(500).JSON(fiber.Map{"error": "db error"})
		}

		// Optional: tell the client where the new resource lives
		c.Location(fmt.Sprintf("/api/product/%d", p.ID))

		// Success message + data
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{
			"message": "Product created successfully",
			"data":    p,
		})
	}
}

// PUT /api/product/:id (full replace)
func UpdateProduct(c *fiber.Ctx) error {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil || id < 1 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var in types.ProductInput
	if err := c.BodyParser(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
	}
	if in.Name == "" || in.Price < 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": "name required, price >= 0"})
	}

	mu.Lock()
	defer mu.Unlock()
	if _, ok := products[id]; !ok {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "product not found"})
	}
	inStockVal := true
	if in.InStock != nil {
		inStockVal = *in.InStock
	}
	products[id] = types.Product{
		ID:      id,
		Name:    in.Name,
		Price:   in.Price,
		InStock: inStockVal,
	}
	return c.JSON(products[id])
}

// PATCH /api/product/:id (partial update)
func PatchProduct(c *fiber.Ctx) error {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil || id < 1 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var patch types.ProductPatch
	if err := c.BodyParser(&patch); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
	}

	mu.Lock()
	defer mu.Unlock()
	existing, ok := products[id]
	if !ok {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "product not found"})
	}

	if patch.Name != nil {
		existing.Name = *patch.Name
	}
	if patch.Price != nil {
		if *patch.Price < 0 {
			return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": "price >= 0"})
		}
		existing.Price = *patch.Price
	}
	if patch.InStock != nil {
		existing.InStock = *patch.InStock
	}
	products[id] = existing
	return c.JSON(existing)
}

// PATCH /api/product/:id (DB-backed partial update, e.g. status update)
func PatchProductDB(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, err := strconv.Atoi(c.Params("id"))
		if err != nil || id < 1 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
		}

		var patch types.ProductPatch
		if err := c.BodyParser(&patch); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
		}

		var p models.Product
		if err := db.First(&p, id).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "product not found"})
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "db error"})
		}

		updates := map[string]any{}
		if patch.Name != nil && strings.TrimSpace(*patch.Name) != "" {
			updates["name"] = strings.TrimSpace(*patch.Name)
		}
		if patch.Price != nil {
			if *patch.Price < 0 {
				return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": "price >= 0"})
			}
			updates["price"] = *patch.Price
		}
		if patch.InStock != nil {
			updates["in_stock"] = *patch.InStock
		}
		if patch.Stock != nil {
			if *patch.Stock < 0 {
				return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": "stock >= 0"})
			}
			updates["stock"] = *patch.Stock
		}
		if patch.Category != nil {
			updates["category"] = strings.TrimSpace(*patch.Category)
		}
		if patch.Description != nil {
			updates["description"] = strings.TrimSpace(*patch.Description)
		}
		if patch.Thumbnail != nil {
			updates["thumbnail"] = strings.TrimSpace(*patch.Thumbnail)
		}
		if patch.Status != nil {
			st := strings.ToLower(strings.TrimSpace(*patch.Status))
			if st != "pending" && st != "active" && st != "rejected" {
				return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": "invalid status (pending, active, rejected)"})
			}
			updates["status"] = st
		}

		if len(updates) > 0 {
			if err := db.Model(&p).Updates(updates).Error; err != nil {
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to update product"})
			}
			if err := db.First(&p, id).Error; err != nil {
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "db error"})
			}
		}

		return c.JSON(fiber.Map{
			"success": true,
			"message": "Product updated successfully",
			"data":    p,
		})
	}
}

// DELETE /api/product/:id (DB-backed delete)
func DeleteProductDB(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, err := strconv.Atoi(c.Params("id"))
		if err != nil || id < 1 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
		}

		var p models.Product
		if err := db.First(&p, id).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "product not found"})
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "db error"})
		}

		if err := db.Delete(&p).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to delete product"})
		}

		// Clean up local uploaded image file if applicable
		if strings.HasPrefix(p.Thumbnail, "/uploads/products/") {
			relPath := filepath.Join(".", filepath.FromSlash(strings.TrimPrefix(p.Thumbnail, "/")))
			_ = os.Remove(relPath)
		}

		return c.JSON(fiber.Map{
			"success": true,
			"message": "Product deleted successfully",
			"id":      id,
		})
	}
}

// DELETE /api/product/:id
func DeleteProduct(c *fiber.Ctx) error {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil || id < 1 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	mu.Lock()
	defer mu.Unlock()
	if _, ok := products[id]; !ok {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "product not found"})
	}
	delete(products, id)
	return c.JSON(fiber.Map{"message": "deleted"})

}
