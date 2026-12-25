package handler

import (
	"context"
	"html/template"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/middleware"
	"github.com/Koril33/dev-order-service/internal/service"
)

type Handler struct {
	svc service.OrderService
}

func New(svc service.OrderService) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(r *gin.Engine) {
	r.SetFuncMap(template.FuncMap{
		"add":           func(a, b int) int { return a + b },
		"sub":           func(a, b int) int { return a - b },
		"currentPrice":  func(p db.Product) int { return p.CurrentPrice(time.Now()) },
		"seckillActive": func(p db.Product) bool { return p.SeckillActive(time.Now()) },
		"datetimeLocal": func(t *time.Time) string {
			if t == nil {
				return ""
			}
			return t.Format("2006-01-02T15:04")
		},
		"brandName": func() string {
			b, _ := h.svc.GetBrand(context.Background())
			return b.Name
		},
	})
	r.LoadHTMLGlob("web/templates/*.html")
	r.Static("/static", "./web/static")

	r.GET("/login", h.loginPage)
	r.POST("/login", h.login)
	r.GET("/register", h.registerPage)
	r.POST("/register", h.register)
	r.GET("/logout", h.logout)
	r.GET("/healthz", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	auth := r.Group("", middleware.AuthRequired())
	{
		auth.GET("/", h.productList)
		auth.GET("/products", h.productList)
		auth.GET("/products/:id", h.productDetail)
		auth.POST("/orders", h.createOrder)
		auth.GET("/orders", h.orderList)
		auth.GET("/orders/:id", h.orderDetail)
		auth.GET("/orders/:id/status", h.orderStatusPartial)
		auth.POST("/orders/:id/pay", h.payOrder)
		auth.POST("/orders/:id/cancel", h.cancelOrder)
		auth.POST("/orders/:id/confirm", h.confirmOrder)
		auth.GET("/me", h.me)
		auth.POST("/me/recharge", h.recharge)
	}

	admin := auth.Group("/admin", middleware.AdminRequired())
	{
		admin.GET("", h.adminHome)
		admin.GET("/products", h.adminProducts)
		admin.POST("/products", h.adminCreateProduct)
		admin.POST("/products/:id/update", h.adminUpdateProduct)
		admin.POST("/products/:id/stock", h.adminAdjustStock)
		admin.GET("/orders", h.adminOrders)
		admin.GET("/orders/export", h.adminExportOrders)
		admin.GET("/settings", h.adminSettings)
		admin.POST("/settings/timeout", h.adminSetTimeout)
		admin.POST("/settings/brand", h.adminSetBrand)
	}
}

func currentUser(c *gin.Context) (int64, string) {
	uid, _ := c.Get("user_id")
	uname, _ := c.Get("username")
	var id int64
	switch v := uid.(type) {
	case int64:
		id = v
	case int:
		id = int64(v)
	case float64:
		id = int64(v)
	}
	name, _ := uname.(string)
	return id, name
}

func (h *Handler) setSession(c *gin.Context, userID int64, username string) {
	session := sessions.Default(c)
	session.Set("user_id", userID)
	session.Set("username", username)
	_ = session.Save()
}

func atoi(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}

// applyCurrentPrice 将商品 Price 覆盖为当前生效售价（商城展示用）。
// 后台需要日常价与活动价，故后台查询不调用此方法。
func applyCurrentPrice(products []db.Product) []db.Product {
	now := time.Now()
	for i := range products {
		products[i].Price = products[i].CurrentPrice(now)
	}
	return products
}
