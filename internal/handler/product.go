package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Koril33/dev-order-service/internal/db"
)

func (h *Handler) productList(c *gin.Context) {
	page := atoi(c.Query("page"), 1)
	size := atoi(c.Query("size"), 12)
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 12
	}
	q := strings.TrimSpace(c.Query("q"))
	category := c.Query("category")
	sort := c.Query("sort")

	// 排序白名单
	orderBy := "id ASC"
	switch sort {
	case "price_asc":
		orderBy = "price ASC"
	case "price_desc":
		orderBy = "price DESC"
	case "stock_desc":
		orderBy = "stock DESC"
	case "newest":
		orderBy = "created_at DESC"
	}

	where := "($1 = '' OR name ILIKE '%' || $1 || '%') AND ($2 = '' OR category = $2)"
	offset := (page - 1) * size

	var total int
	err := h.svc.Pool.QueryRow(c.Request.Context(),
		"SELECT count(*) FROM products WHERE "+where, q, category).Scan(&total)
	if err != nil {
		c.String(http.StatusInternalServerError, "query failed")
		return
	}

	rows, err := h.svc.Pool.Query(c.Request.Context(),
		"SELECT id, name, category, price, stock, is_seckill FROM products WHERE "+where+" ORDER BY "+orderBy+" LIMIT $3 OFFSET $4",
		q, category, size, offset)
	if err != nil {
		c.String(http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	var products []db.Product
	for rows.Next() {
		var p db.Product
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.Price, &p.Stock, &p.IsSeckill); err != nil {
			continue
		}
		products = append(products, p)
	}

	var categoriesCSV string
	_ = h.svc.Pool.QueryRow(c.Request.Context(), "SELECT string_agg(DISTINCT category, ',' ORDER BY category) FROM products").Scan(&categoriesCSV)
	categories := splitNonEmpty(categoriesCSV, ",")

	_, username := currentUser(c)
	c.HTML(http.StatusOK, "products.html", gin.H{
		"username":   username,
		"products":   products,
		"total":      total,
		"page":       page,
		"size":       size,
		"pages":      (total + size - 1) / size,
		"q":          q,
		"category":   category,
		"sort":       sort,
		"categories": categories,
	})
}

func splitNonEmpty(s, sep string) []string {
	if s == "" {
		return []string{}
	}
	parts := strings.Split(s, sep)
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (h *Handler) productDetail(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var p db.Product
	err := h.svc.Pool.QueryRow(c.Request.Context(),
		"SELECT id, name, category, price, stock, is_seckill FROM products WHERE id=$1", id).
		Scan(&p.ID, &p.Name, &p.Category, &p.Price, &p.Stock, &p.IsSeckill)
	if err != nil {
		c.String(http.StatusNotFound, "商品不存在")
		return
	}
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "product.html", gin.H{"username": username, "product": p})
}
