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
	page := atoi(c.Query("page"), 1)
	if page < 1 {
		page = 1
	}
	size := 20
	products, total, err := h.svc.AdminListProducts(c.Request.Context(), page, size)
	if err != nil {
		c.String(http.StatusInternalServerError, "query failed")
		return
	}
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "admin_products.html", gin.H{
		"username": username, "products": products,
		"total": total, "page": page, "pages": (total + size - 1) / size,
	})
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
	if _, err := h.svc.AdminCreateProduct(c.Request.Context(), name, category, price, stock, isSeckill); err != nil {
		c.String(http.StatusInternalServerError, "上架失败")
		return
	}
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
