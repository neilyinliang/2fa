# 2FA 验证码管理器

一个简洁、安全的 2FA (TOTP) 验证码管理 Web 应用，支持配置上传、动态添加密钥和登录防爆破。

## ✨ 特性

- 🔐 **Cookie 认证** - 安全的会话管理，支持持久登录
- 📁 **配置上传** - 无需配置文件，通过 Web 界面上传（仅内存）
- ➕ **动态添加** - 在线添加新密钥，无需重启
- 🛡️ **防爆破** - 登录失败限制，自动锁定保护
- ⏱️ **精准同步** - 30 秒自动刷新，时间精确对齐
- 🎨 **现代 UI** - 暗色主题，响应式设计
- 🐳 **容器化** - Docker 支持，一键部署
- 🚀 **CI/CD** - GitHub Actions 自动构建发布

## 🚀 快速开始

### 方式 1：使用 Docker（推荐）

```bash
# 拉取镜像
docker pull ghcr.io/neilyinliang/2fa:latest

# 运行（无配置文件，通过 Web 上传）
docker run -d -p 8080:8080 --name 2fa ghcr.io/neilyinliang/2fa:latest

# 或挂载配置文件
docker run -d -p 8080:8080 \
  -v $(pwd)/config.yaml:/root/config.yaml:ro \
  --name 2fa ghcr.io/neilyinliang/2fa:latest
```

### 方式 2：使用 Docker Compose

```bash
# 克隆仓库
git clone https://github.com/neilyinliang/2fa.git
cd 2fa

# 启动
docker-compose up -d

# 查看日志
docker-compose logs -f
```

### 方式 3：直接运行二进制

从 [Releases](https://github.com/neilyinliang/2fa/releases) 下载对应平台的二进制文件：

```bash
# Linux amd64
chmod +x 2fa-linux-amd64
./2fa-linux-amd64

# Linux arm64
chmod +x 2fa-linux-arm64
./2fa-linux-arm64
```

访问 http://localhost:8080

## 📝 配置文件

### 从 otpauth 文件生成配置

每行放一个 `otpauth://totp/...` 地址。工具将 YAML 输出到终端；需要保存时可用 shell 重定向：

```bash
go run ./cmd/otpauth2config <文件名> <group[,group...]> > config.yaml
# 示例
go run ./cmd/otpauth2config authenticator.txt Github,Google,NVIDIA > config.yaml
```

工具会从当前目录读取输入文件。输出格式可直接用于本应用；每条记录的名称取账号部分前 4 个字符。Docker 镜像内的可执行文件位于 `/root/bin/otpauth2config`。生成内容包含 TOTP secret，请妥善保管。

### 创建配置文件

复制模板并编辑：

```bash
cp config.yaml.template config.yaml
```

### 配置格式

```yaml
login_password: "your-password"  # 登录密码

groups:
  - name: "工作"
    keys:
      - name: "GitHub"
        secret: "JBSWY3DPEHPK3PXP"
      - name: "Google"
        secret: "ABCDEFGHIJKLMNOP"
  
  - name: "个人"
    keys:
      - name: "Twitter"
        secret: "QRSTUVWXYZ123456"
```

### 三种配置方式

1. **配置文件** - 持久化，适合长期使用
2. **Web 上传** - 临时使用，重启后需重新上传
3. **动态添加** - 在线添加，仅内存存储

## 🔒 安全特性

### 登录防爆破
- 失败 5 次自动锁定 15 分钟
- 失败后延迟响应（1-4 秒递增）
- 基于 IP 地址追踪
- 成功登录自动清除记录

### 会话管理
- HttpOnly Cookie，防止 XSS
- 1 年有效期
- 安全的随机令牌

### 密钥安全
- 配置上传仅在内存中
- 动态添加不持久化
- 适合临时使用场景

## 🛠️ 开发

### 本地构建

```bash
# 克隆仓库
git clone https://github.com/neilyinliang/2fa.git
cd 2fa

# 安装依赖
go mod download

# 构建
go build -o 2fa

# 运行
./2fa
```

### Docker 构建

```bash
# 构建镜像
docker build -t 2fa:latest .

# 运行
docker run -d -p 8080:8080 2fa:latest
```

## 📦 发布

### 创建新版本

```bash
# 打标签
git tag v1.0.0
git push origin v1.0.0
```

GitHub Actions 将自动：
- 构建多平台二进制文件
- 构建并推送 Docker 镜像
- 创建 GitHub Release

### 支持的平台

- Linux amd64
- Linux arm64

## 📖 使用说明

### 首次使用

1. 访问 http://localhost:8080
2. 如无配置文件，上传 `config.yaml`
3. 输入登录密码
4. 查看验证码

### 添加新密钥

1. 点击组标题栏右侧的 `+` 按钮
2. 输入密钥名称和 Secret
3. 点击"添加"
4. 立即生效

### 验证码刷新

- 每 30 秒自动刷新
- 精确对齐到 :00 和 :30 秒
- 显示剩余有效时间

## 🎯 部署建议

### 开发环境
```bash
docker-compose up -d
```

### 生产环境
```bash
docker run -d \
  --name 2fa \
  --restart unless-stopped \
  -p 8080:8080 \
  -v /path/to/config.yaml:/root/config.yaml:ro \
  ghcr.io/neilyinliang/2fa:latest
```

### 反向代理（Nginx）
```nginx
server {
    listen 80;
    server_name 2fa.example.com;

    location / {
        proxy_pass http://localhost:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```

## 📄 许可证

MIT License

## 🤝 贡献

欢迎提交 Issue 和 Pull Request！

## 📮 联系

- GitHub: [@neilyinliang](https://github.com/neilyinliang)
