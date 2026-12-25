package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/service"
	"github.com/Koril33/dev-order-service/internal/store"
)

func (h *Handler) createOrder(c *gin.Context) {
	userID, _ := currentUser(c)

	var lines []service.OrderLine
	// 多商品合并结算：items 为 JSON 数组
	if itemsJSON := c.PostForm("items"); itemsJSON != "" {
		var raw []struct {
			ProductID int64 `json:"product_id"`
			Quantity  int   `json:"quantity"`
		}
		if err := json.Unmarshal([]byte(itemsJSON), &raw); err != nil {
			c.String(http.StatusBadRequest, "参数错误")
			return
		}
		for _, it := range raw {
			if it.ProductID > 0 && it.Quantity > 0 {
				lines = append(lines, service.OrderLine{ProductID: it.ProductID, Quantity: it.Quantity})
			}
		}
		if len(lines) == 0 {
			c.String(http.StatusBadRequest, "参数错误")
			return
		}
	} else {
		// 单商品（兼容旧表单）
		productID := int64(atoi(c.PostForm("product_id"), 0))
		quantity := atoi(c.PostForm("quantity"), 1)
		if productID == 0 || quantity < 1 {
			c.String(http.StatusBadRequest, "参数错误")
			return
		}
		lines = []service.OrderLine{{ProductID: productID, Quantity: quantity}}
	}

	orderNo, err := h.svc.CreateOrder(c.Request.Context(), userID, lines, c.PostForm("idempotency_key"))
	if err != nil {
		msg := "下单失败"
		switch err {
		case store.ErrStockInsufficient:
			msg = "库存不足"
		case store.ErrSeckillLimited:
			msg = "秒杀商品每人限购1件"
		case service.ErrSeckillQuantityInvalid:
			msg = "秒杀商品数量必须为1"
		case store.ErrOrderNotFound:
			msg = "商品不存在"
		case store.ErrProductNotLive:
			msg = "商品已下架或未上架"
		case service.ErrDuplicateSubmit:
			msg = "请勿重复提交订单"
		case service.ErrEmptyOrder, service.ErrInvalidQuantity:
			msg = "订单参数错误"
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
		case store.ErrBalanceInsufficient:
			msg = "余额不足，请先充值"
		case store.ErrOrderExpired:
			msg = "订单已超时，无法支付"
		case store.ErrOrderNotPayable:
			msg = "订单状态不可支付（可能已超时取消）"
		case store.ErrOrderNotFound:
			msg = "订单不存在"
		}
		c.HTML(http.StatusOK, "error.html", gin.H{"message": msg, "back": "/orders/" + orderNo})
		return
	}
	c.Redirect(http.StatusFound, "/orders/"+orderNo)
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

	orders, total, err := h.svc.ListOrders(c.Request.Context(), userID, q, status, page, size)
	if err != nil {
		c.String(http.StatusInternalServerError, "query failed")
		return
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
	o, err := h.svc.GetOrder(c.Request.Context(), userID, orderNo)
	if err != nil {
		c.String(http.StatusNotFound, "订单不存在")
		return
	}
	status, remain, _ := h.svc.OrderStatusRemain(c.Request.Context(), userID, orderNo)
	_, username := currentUser(c)
	c.HTML(http.StatusOK, "order.html", gin.H{"username": username, "o": o, "status": status, "remain": remain, "orderNo": orderNo})
}

func (h *Handler) me(c *gin.Context) {
	userID, username := currentUser(c)
	balance, orderCount, _ := h.svc.GetUser(c.Request.Context(), userID)
	c.HTML(http.StatusOK, "me.html", gin.H{"username": username, "balance": balance, "orderCount": orderCount})
}

func (h *Handler) recharge(c *gin.Context) {
	userID, _ := currentUser(c)
	amount := atoi(c.PostForm("amount"), 100)
	if amount <= 0 {
		amount = 100
	}
	if err := h.svc.Recharge(c.Request.Context(), userID, amount); err != nil {
		c.HTML(http.StatusOK, "error.html", gin.H{"message": "充值失败，请重试", "back": "/me"})
		return
	}
	c.Redirect(http.StatusFound, "/me")
}

// orderStatusPartial 返回订单状态片段（htmx 轮询用）
func (h *Handler) orderStatusPartial(c *gin.Context) {
	userID, _ := currentUser(c)
	orderNo := c.Param("id")
	status, remain, err := h.svc.OrderStatusRemain(c.Request.Context(), userID, orderNo)
	if err != nil {
		c.String(http.StatusNotFound, "订单不存在")
		return
	}
	c.HTML(http.StatusOK, "order_status.html", gin.H{"status": status, "remain": remain, "orderNo": orderNo})
}

// cancelOrder 主动取消订单（仅 CREATED 状态，幂等）
func (h *Handler) cancelOrder(c *gin.Context) {
	userID, _ := currentUser(c)
	orderNo := c.Param("id")
	if _, err := h.svc.GetOrder(c.Request.Context(), userID, orderNo); err != nil {
		c.String(http.StatusNotFound, "订单不存在")
		return
	}
	if err := h.svc.CancelOrder(c.Request.Context(), orderNo, db.CancelSourceUser); err != nil {
		c.HTML(http.StatusOK, "error.html", gin.H{"message": "取消失败", "back": "/orders/" + orderNo})
		return
	}
	c.Redirect(http.StatusFound, "/orders/"+orderNo)
}

// confirmOrder 确认收货（仅本人 SHIPPED 状态，幂等）
func (h *Handler) confirmOrder(c *gin.Context) {
	userID, _ := currentUser(c)
	orderNo := c.Param("id")
	if err := h.svc.ConfirmOrder(c.Request.Context(), userID, orderNo); err != nil {
		c.HTML(http.StatusOK, "error.html", gin.H{"message": "确认收货失败", "back": "/orders/" + orderNo})
		return
	}
	c.Redirect(http.StatusFound, "/orders/"+orderNo)
}
