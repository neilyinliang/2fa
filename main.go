package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"log"
	"os"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pquerna/otp/totp"
	"gopkg.in/yaml.v3"
)

//go:embed index.html
var htmlContent string

// --- 配置结构定义 ---
type KeyItem struct {
	Name   string `yaml:"name" json:"name"`
	Secret string `yaml:"secret" json:"-"` // Secret 不返回给前端，只返回计算后的 Code
}

type Group struct {
	Name string    `yaml:"name" json:"group_name"`
	Keys []KeyItem `yaml:"keys" json:"keys"`
}

type Config struct {
	LoginPassword string  `yaml:"login_password"`
	Groups        []Group `yaml:"groups"`
}

// --- 响应数据结构 ---
type KeyResponse struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

type GroupResponse struct {
	GroupName string        `json:"group_name"`
	Keys      []KeyResponse `json:"keys"`
}

type ApiResponse struct {
	SecondsRemaining int             `json:"seconds_remaining"`
	Groups           []GroupResponse `json:"groups"`
}

var appConfig Config

// 会话管理
var (
	sessions   = make(map[string]bool) // sessionToken -> isValid
	sessionsMu sync.RWMutex
)

// --- 初始化配置 ---
func loadConfig() {
	data, err := os.ReadFile("config.yaml")
	if err != nil {
		log.Fatalf("无法读取配置文件: %v", err)
	}
	err = yaml.Unmarshal(data, &appConfig)
	if err != nil {
		log.Fatalf("无法解析配置文件: %v", err)
	}
}

// 生成随机会话令牌
func generateSessionToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// 认证中间件：检查 session cookie
func authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionToken, err := c.Cookie("session_token")
		if err != nil {
			c.JSON(401, gin.H{"error": "未登录"})
			c.Abort()
			return
		}

		sessionsMu.RLock()
		valid := sessions[sessionToken]
		sessionsMu.RUnlock()

		if !valid {
			c.JSON(401, gin.H{"error": "会话无效"})
			c.Abort()
			return
		}

		c.Next()
	}
}

func main() {
	loadConfig()

	// 设置为 Release 模式
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	// 首页：返回 HTML（无需认证，前端会处理登录状态）
	r.GET("/", func(c *gin.Context) {
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(200, htmlContent)
	})

	// 登录接口
	r.POST("/api/login", func(c *gin.Context) {
		var loginReq struct {
			Password string `json:"password"`
		}
		if err := c.BindJSON(&loginReq); err != nil {
			c.JSON(400, gin.H{"error": "请求格式错误"})
			return
		}

		if loginReq.Password != appConfig.LoginPassword {
			c.JSON(401, gin.H{"error": "密码错误"})
			return
		}

		// 生成会话令牌
		token, err := generateSessionToken()
		if err != nil {
			c.JSON(500, gin.H{"error": "生成会话失败"})
			return
		}

		// 保存会话
		sessionsMu.Lock()
		sessions[token] = true
		sessionsMu.Unlock()

		// 设置 Cookie（有效期 1 年）
		c.SetCookie(
			"session_token",
			token,
			365*24*60*60, // 1 年
			"/",
			"",
			false, // 本地开发用 false，生产环境 HTTPS 用 true
			true,  // HttpOnly
		)

		c.JSON(200, gin.H{"success": true})
	})

	// 登出接口
	r.POST("/api/logout", func(c *gin.Context) {
		sessionToken, err := c.Cookie("session_token")
		if err == nil {
			// 删除会话
			sessionsMu.Lock()
			delete(sessions, sessionToken)
			sessionsMu.Unlock()
		}

		// 清除 Cookie
		c.SetCookie("session_token", "", -1, "/", "", false, true)
		c.JSON(200, gin.H{"success": true})
	})

	// API：获取验证码（需要认证）
	r.GET("/api/codes", authMiddleware(), func(c *gin.Context) {
		now := time.Now()
		// 计算当前时间相对于 30秒 周期的剩余时间
		// Period 是 30s，如果现在是 :05，剩余 25s
		secondsRemaining := 30 - (now.Second() % 30)

		var response []GroupResponse

		for _, group := range appConfig.Groups {
			var keysRes []KeyResponse
			for _, key := range group.Keys {
				// 生成 TOTP
				code, err := totp.GenerateCode(key.Secret, now)
				if err != nil {
					code = "ERROR" // 密钥格式可能错误
				}
				keysRes = append(keysRes, KeyResponse{
					Name: key.Name,
					Code: code,
				})
			}
			response = append(response, GroupResponse{
				GroupName: group.Name,
				Keys:      keysRes,
			})
		}

		c.JSON(200, ApiResponse{
			SecondsRemaining: secondsRemaining,
			Groups:           response,
		})
	})

	log.Println("服务启动在 http://localhost:8080")
	r.Run(":8080")
}
