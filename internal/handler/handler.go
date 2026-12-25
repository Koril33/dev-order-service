package handler

import (
	"html/template"
	"net/http"
	"strconv"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"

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
		"add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b },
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
		auth.GET("/me", h.me)
		auth.POST("/me/recharge", h.recharge)
	}

	admin := auth.Group("/admin", middleware.AdminRequired())
	{
		admin.GET("", h.adminHome)
		admin.GET("/products", h.adminProducts)
		admin.POST("/products", h.adminCreateProduct)
		admin.GET("/settings", h.adminSettings)
		admin.POST("/settings/timeout", h.adminSetTimeout)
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
