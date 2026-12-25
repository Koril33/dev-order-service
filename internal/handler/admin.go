package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/service"
	"github.com/Koril33/dev-order-service/internal/store"
)

// parseDatetime 解析 datetime-local 表单值（"2006-01-02T15:04"），失败返回 nil
func parseDatetime(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	t, err := time.ParseInLocation("2006-01-02T15:04", s, time.Local)
	if err != nil {
		return nil
	}
	return &t
}

// productParamsFromForm 从表单构造后台商品参数（create 与 update 共用）
func productParamsFromForm(c *gin.Context) store.AdminProductParams {
	p := store.AdminProductParams{
		Name:         strings.TrimSpace(c.PostForm("name")),
		Category:     strings.TrimSpace(c.PostForm("category")),
		Description:  strings.TrimSpace(c.PostForm("description")),
		Price:        atoi(c.PostForm("price"), 0),
		Stock:        atoi(c.PostForm("stock"), 0),
		IsSeckill:    c.PostForm("is_seckill") == "on",
		SeckillPrice: atoi(c.PostForm("seckill_price"), 0),
		Status:       c.PostForm("visibility"),
		ImageURL:     strings.TrimSpace(c.PostForm("image_url")),
	}
	if p.Status == "" {
		p.Status = db.ProductLive
	}
	if p.IsSeckill {
		p.SeckillStartAt = parseDatetime(c.PostForm("seckill_start_at"))
		p.SeckillEndAt = parseDatetime(c.PostForm("seckill_end_at"))
	}
	return p
}

func (h *Handler) adminHome(c *gin.Context) {
	_, username := currentUser(c)
	stats, err := h.svc.AdminOverview(c.Request.Context())
	if err != nil {
		stats = store.AdminStats{StatusCounts: map[string]int{}}
	}
	c.HTML(http.StatusOK, "admin.html", gin.H{"username": username, "stats": stats})
}

func (h *Handler) adminProducts(c *gin.Context) {
	page := atoi(c.Query("page"), 1)
	if page < 1 {
		page = 1
	}
	size := 20
	q := strings.TrimSpace(c.Query("q"))
	category := c.Query("category")
	status := c.Query("status")
	products, total, err := h.svc.AdminListProducts(c.Request.Context(), page, size, q, category, status)
	if err != nil {
		c.String(http.StatusInternalServerError, "query failed")
		return
	}
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "admin_products.html", gin.H{
		"username": username, "products": products,
		"total": total, "page": page, "pages": (total + size - 1) / size,
		"q": q, "category": category, "status": status,
	})
}

func (h *Handler) adminCreateProduct(c *gin.Context) {
	p := productParamsFromForm(c)
	if p.Name == "" || p.Category == "" || p.Price <= 0 || p.Stock < 0 {
		c.String(http.StatusBadRequest, "参数错误")
		return
	}
	if _, err := h.svc.AdminCreateProduct(c.Request.Context(), p); err != nil {
		c.String(http.StatusInternalServerError, "上架失败")
		return
	}
	c.Redirect(http.StatusFound, "/admin/products")
}

func (h *Handler) adminUpdateProduct(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.String(http.StatusBadRequest, "参数错误")
		return
	}
	p := productParamsFromForm(c)
	p.ID = id
	if p.Name == "" || p.Category == "" || p.Price <= 0 || p.Stock < 0 {
		c.String(http.StatusBadRequest, "参数错误")
		return
	}
	if err := h.svc.AdminUpdateProduct(c.Request.Context(), p); err != nil {
		c.String(http.StatusInternalServerError, "保存失败")
		return
	}
	c.Redirect(http.StatusFound, "/admin/products")
}

func (h *Handler) adminAdjustStock(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.String(http.StatusBadRequest, "参数错误")
		return
	}
	newStock := atoi(c.PostForm("stock"), -1)
	if newStock < 0 {
		c.String(http.StatusBadRequest, "参数错误")
		return
	}
	if err := h.svc.AdminAdjustStock(c.Request.Context(), id, newStock); err != nil {
		c.String(http.StatusInternalServerError, "调整失败")
		return
	}
	c.Redirect(http.StatusFound, "/admin/products#stock")
}

func (h *Handler) adminOrders(c *gin.Context) {
	page := atoi(c.Query("page"), 1)
	if page < 1 {
		page = 1
	}
	size := 20
	q := strings.TrimSpace(c.Query("q"))
	status := c.Query("status")
	from := c.Query("from")
	orders, total, err := h.svc.AdminListOrders(c.Request.Context(), q, status, from, page, size)
	if err != nil {
		c.String(http.StatusInternalServerError, "query failed")
		return
	}
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "admin_orders.html", gin.H{
		"username": username, "orders": orders,
		"total": total, "page": page, "pages": (total + size - 1) / size,
		"q": q, "status": status, "from": from,
	})
}

func (h *Handler) adminExportOrders(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	status := c.Query("status")
	from := c.Query("from")
	orders, err := h.svc.AdminExportOrders(c.Request.Context(), q, status, from)
	if err != nil {
		c.String(http.StatusInternalServerError, "导出失败")
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="orders.csv"`)
	var b strings.Builder
	b.WriteString("订单号,买家,金额,状态,下单时间,商品明细\n")
	for _, o := range orders {
		items := make([]string, 0, len(o.Items))
		for _, it := range o.Items {
			items = append(items, fmt.Sprintf("%s×%d", it.ProductName, it.Quantity))
		}
		b.WriteString(fmt.Sprintf("%s,%s,%d,%s,%s,%s\n",
			o.OrderNo, o.Username, o.TotalPrice, o.Status, o.CreatedAt, strings.Join(items, ";")))
	}
	c.String(http.StatusOK, b.String())
}

func (h *Handler) adminSettings(c *gin.Context) {
	timeout := h.svc.SettingTimeout(c.Request.Context(), 60)
	brand, _ := h.svc.GetBrand(c.Request.Context())
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "admin_settings.html", gin.H{
		"username": username, "timeout": timeout,
		"brand": brand,
	})
}

func (h *Handler) adminSetTimeout(c *gin.Context) {
	seconds := atoi(c.PostForm("seconds"), 60)
	if seconds < 1 {
		seconds = 60
	}
	if err := h.svc.SetSettingTimeout(c.Request.Context(), seconds); err != nil {
		c.HTML(http.StatusOK, "error.html", gin.H{"message": "保存失败，请重试", "back": "/admin/settings"})
		return
	}
	c.Redirect(http.StatusFound, "/admin/settings")
}

func (h *Handler) adminSetBrand(c *gin.Context) {
	b := service.Brand{
		Name: strings.TrimSpace(c.PostForm("name")),
		Logo: strings.TrimSpace(c.PostForm("logo")),
		Mode: c.PostForm("mode"),
	}
	if b.Name == "" {
		b.Name = "商城"
	}
	if b.Mode == "" {
		b.Mode = "图文"
	}
	if err := h.svc.SetBrand(c.Request.Context(), b); err != nil {
		c.HTML(http.StatusOK, "error.html", gin.H{"message": "品牌保存失败，请重试", "back": "/admin/settings"})
		return
	}
	c.Redirect(http.StatusFound, "/admin/settings")
}
