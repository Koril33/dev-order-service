package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/Koril33/dev-order-service/internal/service"
	"github.com/Koril33/dev-order-service/internal/store"
)

func TestMain(m *testing.M) {
	_ = os.Chdir("../..") // 切到项目根，让 LoadHTMLGlob 找到模板（一次性）
	os.Exit(m.Run())
}

func newTestRouter(svc service.OrderService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	store := cookie.NewStore([]byte("test-secret"))
	r.Use(sessions.Sessions("session", store))
	New(svc).Register(r)
	return r
}

// loginCookie 模拟登录，返回 session cookie
func loginCookie(t *testing.T, r *gin.Engine, username, password string) *http.Cookie {
	t.Helper()
	body := url.Values{}
	body.Set("username", username)
	body.Set("password", password)
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	for _, c := range w.Result().Cookies() {
		if c.Name == "session" {
			return c
		}
	}
	t.Fatal("login 未返回 session cookie")
	return nil
}

// H1 消费者调后管接口返回 403
func TestConsumerCannotAccessAdmin(t *testing.T) {
	r := newTestRouter(&mockOrderService{})
	cookie := loginCookie(t, r, "alice", "123456")

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)
}

// H2 后管上架负价格拒绝
func TestAdminCreateProductNegativePrice(t *testing.T) {
	r := newTestRouter(&mockOrderService{})
	cookie := loginCookie(t, r, "admin", "123456")

	body := url.Values{}
	body.Set("name", "x")
	body.Set("category", "c")
	body.Set("price", "-1")
	body.Set("stock", "10")
	req := httptest.NewRequest(http.MethodPost, "/admin/products", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// H3 下单数量 0 拒绝
func TestCreateOrderInvalidQuantity(t *testing.T) {
	r := newTestRouter(&mockOrderService{})
	cookie := loginCookie(t, r, "alice", "123456")

	body := url.Values{}
	body.Set("product_id", "1")
	body.Set("quantity", "0")
	req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// H4 未上架商品下单返回错误页
func TestCreateOrderProductNotFound(t *testing.T) {
	svc := &mockOrderService{
		createOrderFn: func(ctx context.Context, userID int64, items []service.OrderLine, idempotencyKey string) (string, error) {
			return "", store.ErrOrderNotFound
		},
	}
	r := newTestRouter(svc)
	cookie := loginCookie(t, r, "alice", "123456")

	body := url.Values{}
	body.Set("product_id", "999")
	body.Set("quantity", "1")
	req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "商品不存在")
}

// H5 支付他人订单返回错误
func TestPayOrderNotFound(t *testing.T) {
	svc := &mockOrderService{
		payOrderFn: func(ctx context.Context, userID int64, orderNo string) error {
			return store.ErrOrderNotFound
		},
	}
	r := newTestRouter(svc)
	cookie := loginCookie(t, r, "alice", "123456")

	req := httptest.NewRequest(http.MethodPost, "/orders/xxx/pay", nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "订单不存在")
}
