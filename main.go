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

	// 防爆破：记录登录失败次数和锁定时间
	loginAttempts   = make(map[string]int)       // IP -> 失败次数
	lockoutUntil    = make(map[string]time.Time) // IP -> 锁定到期时间
	loginAttemptsMu sync.Mutex
)

// 配置状态管理
var (
	configLoaded   bool = false
	configFromFile bool = false
	configMu       sync.RWMutex
)

// --- 初始化配置 ---
func loadConfig() {
	data, err := os.ReadFile("config.yaml")
	if err != nil {
		// 配置文件不存在，等待用户上传
		log.Println("未找到 config.yaml，等待用户上传配置文件")
		configMu.Lock()
		configLoaded = false
		configFromFile = false
		configMu.Unlock()
		return
	}

	err = yaml.Unmarshal(data, &appConfig)
	if err != nil {
		log.Fatalf("无法解析配置文件: %v", err)
	}

	configMu.Lock()
	configLoaded = true
	configFromFile = true
	configMu.Unlock()
	log.Println("已从 config.yaml 加载配置")
}

// 从内存加载配置（用于上传的配置）
func loadConfigFromBytes(data []byte) error {
	var tempConfig Config
	err := yaml.Unmarshal(data, &tempConfig)
	if err != nil {
		return err
	}

	configMu.Lock()
	appConfig = tempConfig
	configLoaded = true
	configFromFile = false
	configMu.Unlock()

	log.Println("已从上传文件加载配置（仅内存）")
	return nil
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

	// 配置状态检查接口（无需认证）
	r.GET("/api/config-status", func(c *gin.Context) {
		configMu.RLock()
		loaded := configLoaded
		fromFile := configFromFile
		configMu.RUnlock()

		c.JSON(200, gin.H{
			"loaded":    loaded,
			"from_file": fromFile,
		})
	})

	// 配置上传接口（无需认证）
	r.POST("/api/upload-config", func(c *gin.Context) {
		// 读取上传的文件内容
		file, err := c.FormFile("config")
		if err != nil {
			c.JSON(400, gin.H{"error": "未找到上传文件"})
			return
		}

		// 打开文件
		fileContent, err := file.Open()
		if err != nil {
			c.JSON(500, gin.H{"error": "无法读取文件"})
			return
		}
		defer fileContent.Close()

		// 读取文件内容
		data := make([]byte, file.Size)
		_, err = fileContent.Read(data)
		if err != nil {
			c.JSON(500, gin.H{"error": "读取文件失败"})
			return
		}

		// 加载配置到内存
		err = loadConfigFromBytes(data)
		if err != nil {
			c.JSON(400, gin.H{"error": "配置文件格式错误: " + err.Error()})
			return
		}

		c.JSON(200, gin.H{"success": true, "message": "配置已加载（仅内存）"})
	})

	// 登录接口
	r.POST("/api/login", func(c *gin.Context) {
		clientIP := c.ClientIP()

		// 1. 检查是否被锁定
		loginAttemptsMu.Lock()
		if lockTime, exists := lockoutUntil[clientIP]; exists {
			if time.Now().Before(lockTime) {
				remaining := int(time.Until(lockTime).Seconds())
				loginAttemptsMu.Unlock()
				c.JSON(429, gin.H{
					"error":             "登录失败次数过多，账号已被锁定",
					"lockout_remaining": remaining,
				})
				return
			}
			// 锁定时间已过，清除记录
			delete(lockoutUntil, clientIP)
			delete(loginAttempts, clientIP)
		}
		loginAttemptsMu.Unlock()

		// 检查配置是否已加载
		configMu.RLock()
		loaded := configLoaded
		configMu.RUnlock()

		if !loaded {
			c.JSON(400, gin.H{"error": "配置未加载，请先上传配置文件"})
			return
		}

		var loginReq struct {
			Password string `json:"password"`
		}
		if err := c.BindJSON(&loginReq); err != nil {
			c.JSON(400, gin.H{"error": "请求格式错误"})
			return
		}

		// 2. 验证密码
		if loginReq.Password != appConfig.LoginPassword {
			// 密码错误，记录失败次数
			loginAttemptsMu.Lock()
			loginAttempts[clientIP]++
			attempts := loginAttempts[clientIP]

			// 失败 5 次后锁定 15 分钟
			if attempts >= 5 {
				lockoutUntil[clientIP] = time.Now().Add(15 * time.Minute)
				loginAttemptsMu.Unlock()
				log.Printf("IP %s 登录失败 %d 次，已锁定 15 分钟", clientIP, attempts)
				c.JSON(429, gin.H{
					"error":             "登录失败次数过多，账号已被锁定 15 分钟",
					"lockout_remaining": 900,
				})
				return
			}
			loginAttemptsMu.Unlock()

			// 失败后延迟响应（防止快速爆破）
			time.Sleep(time.Duration(attempts) * time.Second)

			log.Printf("IP %s 登录失败，当前失败次数: %d", clientIP, attempts)
			c.JSON(401, gin.H{"error": "密码错误"})
			return
		}

		// 3. 登录成功，清除失败记录
		loginAttemptsMu.Lock()
		delete(loginAttempts, clientIP)
		delete(lockoutUntil, clientIP)
		loginAttemptsMu.Unlock()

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

	// 添加密钥接口（需要认证）
	r.POST("/api/add-key", authMiddleware(), func(c *gin.Context) {
		var req struct {
			GroupName string `json:"group_name"`
			KeyName   string `json:"key_name"`
			Secret    string `json:"secret"`
		}

		if err := c.BindJSON(&req); err != nil {
			c.JSON(400, gin.H{"error": "请求格式错误"})
			return
		}

		// 验证输入
		if req.GroupName == "" || req.KeyName == "" || req.Secret == "" {
			c.JSON(400, gin.H{"error": "组名、密钥名称和密钥不能为空"})
			return
		}

		// 验证密钥格式（尝试生成 TOTP）
		_, err := totp.GenerateCode(req.Secret, time.Now())
		if err != nil {
			c.JSON(400, gin.H{"error": "密钥格式错误，无法生成验证码"})
			return
		}

		// 查找组并添加密钥
		configMu.Lock()
		defer configMu.Unlock()

		groupFound := false
		for i := range appConfig.Groups {
			if appConfig.Groups[i].Name == req.GroupName {
				// 检查密钥名称是否已存在
				for _, key := range appConfig.Groups[i].Keys {
					if key.Name == req.KeyName {
						c.JSON(400, gin.H{"error": "该组中已存在同名密钥"})
						return
					}
				}

				// 添加新密钥
				appConfig.Groups[i].Keys = append(appConfig.Groups[i].Keys, KeyItem{
					Name:   req.KeyName,
					Secret: req.Secret,
				})
				groupFound = true
				break
			}
		}

		if !groupFound {
			c.JSON(404, gin.H{"error": "未找到指定的组"})
			return
		}

		log.Printf("已添加密钥: %s 到组: %s（仅内存）", req.KeyName, req.GroupName)
		c.JSON(200, gin.H{"success": true, "message": "密钥已添加"})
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
