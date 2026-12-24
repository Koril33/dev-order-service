package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Koril33/dev-order-service/internal/service"
)

func (h *Handler) createOrder(c *gin.Context) {
	userID, _ := currentUser(c)
	productID := int64(atoi(c.PostForm("product_id"), 0))
	quantity := atoi(c.PostForm("quantity"), 1)
	if productID == 0 || quantity < 1 {
		c.String(http.StatusBadRequest, "参数错误")
		return
	}
	orderNo, err := h.svc.CreateOrder(c.Request.Context(), userID, productID, quantity)
	if err != nil {
		msg := "下单失败"
		switch err {
		case service.ErrStockInsufficient:
			msg = "库存不足"
		case service.ErrSeckillLimited:
			msg = "秒杀商品每人限购1件"
		}
		c.HTML(http.StatusOK, "error.html", gin.H{"message": msg, "back": "/products"})
		return
	}
	c.Redirect(http.StatusFound, "/orders/"+orderNo)
}

func (h *Handler) payOrder(c *gin.Context) {
	userID, _ := currentUser(c)
	orderNo := c.Param("id")
	err := h.svc.PayOrder(c.Request.Context(), userID, orderNo)
	if err != nil {
		msg := "支付失败"
		switch err {
		case service.ErrBalanceInsufficient:
			msg = "余额不足，请先充值"
		case service.ErrOrderNotPayable:
			msg = "订单状态不可支付（可能已超时取消）"
		case service.ErrOrderNotFound:
			msg = "订单不存在"
		}
		c.HTML(http.StatusOK, "error.html", gin.H{"message": msg, "back": "/orders/" + orderNo})
		return
	}
	c.Redirect(http.StatusFound, "/orders/"+orderNo)
}

type orderRow struct {
	OrderNo    string
	ProductName string
	Quantity   int
	TotalPrice int
	Status     string
	CreatedAt  string
}

func (h *Handler) orderList(c *gin.Context) {
	userID, _ := currentUser(c)
	page := atoi(c.Query("page"), 1)
	size := atoi(c.Query("size"), 10)
	if page < 1 {
		page = 1
	}
	q := strings.TrimSpace(c.Query("q"))
	status := c.Query("status")

	where := "o.user_id = $1 AND ($2 = '' OR p.name ILIKE '%' || $2 || '%') AND ($3 = '' OR o.status = $3)"
	var total int
	_ = h.svc.Pool.QueryRow(c.Request.Context(),
		"SELECT count(*) FROM orders o JOIN products p ON o.product_id=p.id WHERE "+where, userID, q, status).Scan(&total)

	rows, err := h.svc.Pool.Query(c.Request.Context(),
		"SELECT o.order_no, p.name, o.quantity, o.total_price, o.status, to_char(o.created_at,'YYYY-MM-DD HH24:MI:SS') "+
			"FROM orders o JOIN products p ON o.product_id=p.id WHERE "+where+
			" ORDER BY o.created_at DESC LIMIT $4 OFFSET $5",
		userID, q, status, size, (page-1)*size)
	if err != nil {
		c.String(http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	var orders []orderRow
	for rows.Next() {
		var o orderRow
		if err := rows.Scan(&o.OrderNo, &o.ProductName, &o.Quantity, &o.TotalPrice, &o.Status, &o.CreatedAt); err == nil {
			orders = append(orders, o)
		}
	}
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "orders.html", gin.H{
		"username": username,
		"orders":   orders,
		"total":    total,
		"page":     page,
		"pages":    (total + size - 1) / size,
		"q":        q,
		"status":   status,
	})
}

func (h *Handler) orderDetail(c *gin.Context) {
	userID, _ := currentUser(c)
	orderNo := c.Param("id")
	var o struct {
		OrderNo    string
		ProductName string
		Quantity   int
		TotalPrice int
		Status     string
		CreatedAt  string
		PaidAt     *string
		ShippedAt  *string
		CancelledAt *string
	}
	err := h.svc.Pool.QueryRow(c.Request.Context(),
		"SELECT o.order_no, p.name, o.quantity, o.total_price, o.status, "+
			"to_char(o.created_at,'YYYY-MM-DD HH24:MI:SS'), "+
			"to_char(o.paid_at,'YYYY-MM-DD HH24:MI:SS'), to_char(o.shipped_at,'YYYY-MM-DD HH24:MI:SS'), to_char(o.cancelled_at,'YYYY-MM-DD HH24:MI:SS') "+
			"FROM orders o JOIN products p ON o.product_id=p.id WHERE o.order_no=$1 AND o.user_id=$2",
		orderNo, userID).
		Scan(&o.OrderNo, &o.ProductName, &o.Quantity, &o.TotalPrice, &o.Status, &o.CreatedAt, &o.PaidAt, &o.ShippedAt, &o.CancelledAt)
	if err != nil {
		c.String(http.StatusNotFound, "订单不存在")
		return
	}
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "order.html", gin.H{"username": username, "o": o})
}

func (h *Handler) me(c *gin.Context) {
	userID, username := currentUser(c)
	var balance int
	var orderCount int
	_ = h.svc.Pool.QueryRow(c.Request.Context(), "SELECT balance FROM users WHERE id=$1", userID).Scan(&balance)
	_ = h.svc.Pool.QueryRow(c.Request.Context(), "SELECT count(*) FROM orders WHERE user_id=$1", userID).Scan(&orderCount)
	c.HTML(http.StatusOK, "me.html", gin.H{"username": username, "balance": balance, "orderCount": orderCount})
}

func (h *Handler) recharge(c *gin.Context) {
	userID, _ := currentUser(c)
	amount := atoi(c.PostForm("amount"), 100)
	if amount <= 0 {
		amount = 100
	}
	_, _ = h.svc.Pool.Exec(c.Request.Context(), "UPDATE users SET balance=balance+$1 WHERE id=$2", amount, userID)
	c.Redirect(http.StatusFound, "/me")
}
