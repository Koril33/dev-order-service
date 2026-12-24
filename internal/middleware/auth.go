package middleware

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// AuthRequired 校验登录态（内存 session）
func AuthRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		session := sessions.Default(c)
		userID := session.Get("user_id")
		if userID == nil {
			c.Redirect(http.StatusFound, "/login?next="+c.Request.URL.Path)
			c.Abort()
			return
		}
		c.Set("user_id", userID)
		c.Set("username", session.Get("username"))
		c.Next()
	}
}

// AdminRequired 校验管理员（username == admin）
func AdminRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		username, _ := c.Get("username")
		if username != "admin" {
			c.String(http.StatusForbidden, "仅管理员可访问")
			c.Abort()
			return
		}
		c.Next()
	}
}
