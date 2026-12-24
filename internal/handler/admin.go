package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) adminHome(c *gin.Context) {
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "admin.html", gin.H{"username": username})
}

func (h *Handler) adminProducts(c *gin.Context) {
	rows, err := h.svc.Pool.Query(c.Request.Context(),
		"SELECT id, name, category, price, stock, is_seckill FROM products ORDER BY id DESC LIMIT 100")
	if err != nil {
		c.String(http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()
	type p struct {
		ID        int64
		Name      string
		Category  string
		Price     int
		Stock     int
		IsSeckill bool
	}
	var products []p
	for rows.Next() {
		var x p
		if rows.Scan(&x.ID, &x.Name, &x.Category, &x.Price, &x.Stock, &x.IsSeckill) == nil {
			products = append(products, x)
		}
	}
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "admin_products.html", gin.H{"username": username, "products": products})
}

func (h *Handler) adminCreateProduct(c *gin.Context) {
	name := c.PostForm("name")
	category := c.PostForm("category")
	price := atoi(c.PostForm("price"), 0)
	stock := atoi(c.PostForm("stock"), 0)
	isSeckill := c.PostForm("is_seckill") == "on"

	if name == "" || category == "" || price <= 0 || stock < 0 {
		c.String(http.StatusBadRequest, "参数错误")
		return
	}
	var id int64
	err := h.svc.Pool.QueryRow(c.Request.Context(),
		"INSERT INTO products(name, category, price, stock, is_seckill) VALUES($1,$2,$3,$4,$5) RETURNING id",
		name, category, price, stock, isSeckill).Scan(&id)
	if err != nil {
		c.String(http.StatusInternalServerError, "上架失败")
		return
	}
	// Redis 预热库存
	_ = h.svc.Cache.SetStock(c.Request.Context(), id, stock)
	c.Redirect(http.StatusFound, "/admin/products")
}

func (h *Handler) adminSettings(c *gin.Context) {
	timeout := h.svc.SettingTimeout(c.Request.Context(), 60)
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "admin_settings.html", gin.H{"username": username, "timeout": timeout})
}

func (h *Handler) adminSetTimeout(c *gin.Context) {
	seconds := atoi(c.PostForm("seconds"), 60)
	if seconds < 1 {
		seconds = 60
	}
	_ = h.svc.SetSettingTimeout(c.Request.Context(), seconds)
	c.Redirect(http.StatusFound, "/admin/settings")
}
