package handler

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

func (h *Handler) loginPage(c *gin.Context) {
	c.HTML(http.StatusOK, "login.html", gin.H{})
}

func (h *Handler) login(c *gin.Context) {
	username := c.PostForm("username")
	password := c.PostForm("password")
	id, err := h.svc.Login(c.Request.Context(), username, password)
	if err != nil {
		c.HTML(http.StatusOK, "login.html", gin.H{"error": "用户名或密码错误"})
		return
	}
	h.setSession(c, id, username)
	c.Redirect(http.StatusFound, "/products")
}

func (h *Handler) registerPage(c *gin.Context) {
	c.HTML(http.StatusOK, "register.html", gin.H{})
}

func (h *Handler) register(c *gin.Context) {
	username := c.PostForm("username")
	password := c.PostForm("password")
	if username == "" || len(password) < 1 {
		c.HTML(http.StatusOK, "register.html", gin.H{"error": "用户名和密码不能为空"})
		return
	}
	id, err := h.svc.Register(c.Request.Context(), username, password)
	if err != nil {
		c.HTML(http.StatusOK, "register.html", gin.H{"error": "用户名已存在"})
		return
	}
	h.setSession(c, id, username)
	c.Redirect(http.StatusFound, "/products")
}

func (h *Handler) logout(c *gin.Context) {
	session := sessions.Default(c)
	session.Clear()
	_ = session.Save()
	c.Redirect(http.StatusFound, "/login")
}
