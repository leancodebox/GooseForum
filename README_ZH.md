<div align="center">
  <img src="resource/static/pic/icon_300.webp?t=1788958424" width="140"/>
  <h1>GooseForum</h1>
  <p>让交流发生，让内容沉淀，让社区成长。</p>

  <p>
    <a href="https://github.com/leancodebox/GooseForum/releases"><img src="https://img.shields.io/github/release/leancodebox/GooseForum.svg" alt="GitHub release"></a>
    <a href="https://github.com/avelino/awesome-go"><img src="https://awesome.re/mentioned-badge-flat.svg" alt="Mentioned in Awesome Go"></a>
    <a href="https://golang.org"><img src="https://img.shields.io/badge/Go-1.27.4+-blue.svg" alt="Go version"></a>
    <a href="https://tailwindcss.com"><img src="https://img.shields.io/badge/TailwindCSS-4-blue.svg" alt="TailwindCSS"></a>
    <a href="LICENSE"><img src="https://img.shields.io/github/license/leancodebox/GooseForum.svg" alt="License"></a>
    <a href="https://github.com/leancodebox/GooseForum/stargazers"><img src="https://img.shields.io/github/stars/leancodebox/GooseForum.svg?style=social" alt="GitHub stars"></a>
  </p>

  <p><a href="README_ZH.md">中文</a> | <a href="README.md">English</a></p>
</div>

![GooseForum 界面预览](https://github.com/leancodebox/assert/blob/main/gooseforum-readme-poster.webp?raw=true)

GooseForum 是一个可自托管的开源论坛，支持社区讨论、问答和知识分享。

[在线体验](https://gooseforum.online/) · [下载最新版本](https://github.com/leancodebox/GooseForum/releases)

## 我们的理念

**GooseForum 是一种关于如何构建社区的理念，而不是一种固定的社区形态。**

我们相信，一个优秀的论坛应该依赖少、开箱即用，也该给每个社区留出自由生长的空间。

## 核心特性

- **讨论与问答**：使用 Markdown 发布主题、回复和附件。在问答分类中采纳回复，并按解决状态筛选主题。
- **社区互动**：通过通知、私信和用户主页参与交流。主站适配桌面与移动端，并提供可直接访问的服务端 HTML 页面。
- **社区管理**：在管理后台配置分类、角色和访问权限，管理注册方式、内容和账号。支持双因素认证。
- **站点外观**：自定义 Logo、品牌文案和页脚，在主题工作台预览和发布浅色及深色主题。
- **自主部署**：单个可执行文件内置前端资源，默认使用 SQLite 并支持定时备份，也可使用 MySQL 或 PostgreSQL。

## 快速开始

### 下载并启动

从 [GitHub Releases](https://github.com/leancodebox/GooseForum/releases) 下载与你的操作系统和 CPU 架构匹配的压缩包。以下以 Linux x86-64 为例。

```bash
tar -zxvf GooseForum_Linux_x86_64.tar.gz
chmod +x ./GooseForum
./GooseForum serve
```

访问 [http://localhost:5234](http://localhost:5234)。首次部署时，第一个注册的账号会自动成为管理员。注册后可访问 `/admin`。

### 从源码构建

环境要求：

- Go 1.27.4 或以上，以 [go.mod](go.mod) 为准
- Node.js 24，具体版本见 [resource/.node-version](resource/.node-version)
- pnpm，具体版本见 [resource/package.json](resource/package.json) 中的 `packageManager`

```bash
git clone https://github.com/leancodebox/GooseForum.git
cd GooseForum

pnpm --dir resource install --frozen-lockfile
pnpm --dir resource build
go build -ldflags="-w -s" -o GooseForum .
./GooseForum serve
```

### 配置

GooseForum 首次启动会自动创建 `config.toml`，默认使用 SQLite。

```toml
[app]
env = "production"

[server]
port = 5234
url = "http://localhost"

[db.default]
connection = "sqlite"
path = "./storage/database/sqlite.db"
```

生产部署时，通过反向代理提供 HTTPS 访问，将 `server.url` 设为站点对外访问的完整地址，并备份 `config.toml` 和数据库。注册、邮件等站点设置可在管理后台维护。数据库连接、备份和安全配置见 [配置文档](docs/configuration_ZH.md)。

### 管理命令

```bash
./GooseForum migrate
./GooseForum set-user-admin <用户ID>
./GooseForum set-user-password <用户ID> <密码>
```

## 本地开发

后端使用 Go、Fiber v3 和 GORM。主站与管理后台使用 React、TypeScript、Vite 和 Tailwind CSS，Go 同时提供页面数据及 HTML。

安装前端依赖后，在全新检出的仓库中运行 `go run . --help` 生成 `config.toml`，然后将 `[app]` 下的 `env` 设为 `"local"`。在仓库根目录分别打开两个终端运行。

```bash
# 终端一：启动 Go 后端并启用热重载
air

# 终端二：启动 Vite
pnpm --dir resource dev
```

打开 [http://localhost:3011](http://localhost:3011) 开发主站，或访问同一端口下的 `/admin` 开发管理后台。Vite 默认将后端请求代理到 `http://127.0.0.1:5234`。

## 项目结构

| 目录 | 用途 |
| --- | --- |
| `app/` | HTTP 路由、业务服务、数据模型和 CLI |
| `resource/apps/web/` | 主站与管理后台入口 |
| `resource/packages/` | 默认主题、客户端、运行时和共享组件等前端包 |
| `resource/templates/` | Go HTML 模板 |
| `docs/` | 配置及功能文档 |

## 文档

- [文档目录](docs/README.md)
- [配置文档](docs/configuration_ZH.md)
- [前端工作区](resource/README.md)
- [注册控制](docs/registration-controls.md)
- [双因素认证](docs/two-factor-authentication.md)

## 许可证

MIT License，见 [LICENSE](LICENSE)。
