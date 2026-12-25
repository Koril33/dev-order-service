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

	products, total, categories, err := h.svc.ListProducts(c.Request.Context(), q, category, sort, page, size)
	if err != nil {
		c.String(http.StatusInternalServerError, "query failed")
		return
	}
	products = applyCurrentPrice(products)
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

func (h *Handler) productDetail(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	p, err := h.svc.GetProduct(c.Request.Context(), id)
	if err != nil {
		c.String(http.StatusNotFound, "商品不存在")
		return
	}
	p = applyCurrentPrice([]db.Product{p})[0]
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "product.html", gin.H{"username": username, "product": p})
}
