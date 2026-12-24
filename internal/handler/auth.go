package handler

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

func (h *Handler) loginPage(c *gin.Context) {
	c.HTML(http.StatusOK, "login.html", gin.H{})
}

func (h *Handler) login(c *gin.Context) {
	username := c.PostForm("username")
	password := c.PostForm("password")

	var id int64
	var hash string
	err := h.svc.Pool.QueryRow(c.Request.Context(),
		"SELECT id, password_hash FROM users WHERE username=$1", username).Scan(&id, &hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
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
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		c.HTML(http.StatusOK, "register.html", gin.H{"error": "注册失败"})
		return
	}
	// 新用户默认余额 1000 元
	var id int64
	err = h.svc.Pool.QueryRow(c.Request.Context(),
		"INSERT INTO users(username, password_hash, balance) VALUES($1,$2,1000) RETURNING id",
		username, string(hash)).Scan(&id)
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
