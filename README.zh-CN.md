# GoPHP

[English](README.md) | **简体中文**

<p align="center">
  <img src="assets/gophp-logo.jpg" alt="GoPHP Logo" width="280">
</p>

[![License: AGPL-3.0-only](https://img.shields.io/badge/License-AGPL--3.0--only-blue.svg)](LICENSE)

GoPHP 是使用 Go 语言独立实现的 PHP 解释器，兼容目标为 PHP 7.4。项目不依赖
PHP-FPM 或 Zend Engine，内置词法分析器、Pratt 语法分析器、AST 求值器、HTTP
服务器及常用扩展，编译产物为单一可执行文件。

> GoPHP 为独立实现，与 The PHP Group 无关联，亦未包含 PHP 或 Zend Engine
> 的任何源码。"PHP" 为 The PHP Group 的商标。

## 兼容性验证

以下应用已在开发环境中完成运行验证，覆盖数据库访问、URL 重写、会话管理与
文件上传等场景：

- WordPress 5.x（含 `/wp-json/` REST 重写）
- Laravel / Lumen（Blade 模板、Eloquent、登录与 JWT）
- MediaWiki 1.35 / 1.39（安装器与扩展）
- BookStack、Koel、Adminer、h2cms 等

上述应用均为第三方项目，**不包含在本仓库中**。运行时需将其部署至 Web 根目录
（`./www/`）。

## 主要特性

- 自研 Lexer 与 Pratt Parser，支持 HTML/PHP 混排、命名空间、trait、接口、
  生成器、闭包与引用、异常、魔术方法
- 近 900 个内置函数注册项，覆盖 Core/standard、pcre、mbstring、openssl、
  curl、hash、filter、ctype、json、xml/dom、zip、exif、intl、APCu、
  mysqli、PDO、session、gd 等扩展
- 内置 HTTP 服务器：front-controller fallback、WordPress REST 重写、
  文件上传、Cookie/Session、`php://input`、HTTP 响应头
- CLI 执行、交互式 REPL、`php.ini` 配置、AST 缓存、pprof 端点
- 纯 Go 实现，单一二进制，无 CGO 依赖

## 快速开始

[Releases](https://github.com/tang30000/gophp/releases) 提供 Windows 与 Linux
平台的 amd64、arm64 预编译二进制。建议下载后使用随附的 `SHA256SUMS.txt`
校验文件完整性：

```sh
# Windows
gophp-windows-amd64.exe version

# Linux
chmod +x gophp-linux-amd64
./gophp-linux-amd64 version
```

从源码构建（要求 Go 1.24 及以上）：

```sh
git clone https://github.com/tang30000/gophp.git
cd gophp
go build -o gophp ./cmd/gophp      # 等价命令：make build
```

执行 PHP 脚本：

```sh
echo '<?php echo "Hello from GoPHP\n";' > hello.php
./gophp hello.php
```

交互式 REPL（无参数启动）：

```sh
./gophp
```

启动内置 HTTP 服务器。Web 根目录为**当前目录下的 `www/`**；首次启动将自动
创建 `gophp_system/` 及 `gophp_system/config/php.ini`：

```sh
mkdir -p www
echo "<?php echo 'Hello from GoPHP';" > www/index.php
./gophp -S localhost:8080
# 访问 http://localhost:8080/
```

其他命令：

```sh
./gophp version                          # 版本信息
./gophp -d display_errors=On script.php  # 覆盖 php.ini 配置
```

服务器模式下，pprof 端点监听 `http://localhost:6060/debug/pprof/`。

## 基本用法

### 命令行脚本

以下示例保存为 `demo.php`：

```php
<?php
$name = "world";
$nums = [1, 2, 3];

function twice($n) { return $n * 2; }

class Greeter {
    public $prefix = "Hello";
    public function say($who) { return $this->prefix . ", " . $who . "!"; }
}

$g = new Greeter();
echo $g->say($name), "\n";

foreach ($nums as $n) {
    echo $n . " x 2 = " . twice($n) . "\n";
}

echo "count=", count($nums), " json=", json_encode($nums), "\n";
```

```sh
./gophp demo.php
```

执行结果：

```text
Hello, world!
1 x 2 = 2
2 x 2 = 4
3 x 2 = 6
count=3 json=[1,2,3]
```

支持 HTML 与 PHP 混排，`<?php ... ?>` 标记之外的内容将原样输出：

```php
<h1><?php echo $title; ?></h1>
```

### Web 请求

将 `www/index.php` 内容替换为：

```php
<?php
header("Content-Type: application/json");
echo json_encode([
    "method" => $_SERVER["REQUEST_METHOD"],
    "name"   => $_GET["name"] ?? "anonymous",
    "query"  => $_SERVER["QUERY_STRING"],
    "time"   => date("c"),
]);
```

启动服务器并发送请求：

```sh
./gophp -S localhost:8080
curl "http://localhost:8080/?name=tang"
```

响应示例：

```json
{"method":"GET","name":"tang","query":"name=tang","time":"..."}
```

支持的超全局变量包括 `$_GET`、`$_POST`、`$_SERVER`、`$_COOKIE`、`$_FILES`、
`$_SESSION`（调用 `session_start()` 后可用）与 `$GLOBALS`。原始请求体可通过
`file_get_contents("php://input")` 读取；`header()` 设置的响应头将返回客户端。

### 数据库

```php
<?php
$pdo = new PDO("mysql:host=127.0.0.1;dbname=test", "user", "pass");
foreach ($pdo->query("SELECT id, name FROM users") as $row) {
    echo $row["id"], "\t", $row["name"], "\n";
}
```

也可使用 `mysqli` 扩展（`new mysqli(...)` / `mysqli_query`）。连接参数需按实际
环境调整；连接池容量、空闲连接数与超时由首次启动生成的
`gophp_system/config/php.ini` 中 `[pdo]` / `[mysqli]` 段配置。

### 常用命令

| 命令 | 说明 |
|---|---|
| `gophp script.php` | 执行 PHP 脚本 |
| `gophp`（无参数） | 启动交互式 REPL |
| `gophp -S addr:port` | 启动内置 HTTP 服务器（Web 根目录为 `./www/`） |
| `gophp -d key=value ...` | 覆盖 php.ini 配置项，可重复指定 |
| `gophp version` | 输出版本信息 |

## 目录结构

| 路径 | 内容 |
|---|---|
| `cmd/gophp/` | 程序入口：CLI / HTTP 服务器 / REPL |
| `pkg/token`, `pkg/lexer`, `pkg/parser`, `pkg/ast` | 前端 |
| `pkg/object` | 值系统、作用域与引用 |
| `pkg/evaluator` | AST 求值器、内置函数与内置类 |
| `pkg/server` | HTTP 服务器与请求处理 |
| `pkg/pdo`, `pkg/mysqli`, `pkg/session`, `pkg/apcu`, `pkg/sys`, `pkg/utils`, `pkg/config` | 扩展与基础设施 |

## 测试

```sh
go test ./...      # 等价命令：make test
```

## 兼容性说明

GoPHP 实现 PHP 7.4 的**实用子集**，并非对 PHP 官方行为的完整复刻：部分 PHP 8
语法及少数扩展的边界行为可能存在缺失或差异。项目目标为支撑真实应用运行，而非
逐条通过 PHP 官方测试套件。如遇不兼容行为，请提供基于真实应用的最小复现并
提交 Issue。

## 参与贡献

贡献流程与规范参见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

**AGPL-3.0-only** — Copyright (C) 2026 tang30000，详见 [LICENSE](LICENSE)
与 [NOTICE](NOTICE)。

- 个人使用、研究、教育与评估：免费，无需另行授权。
- 商业使用及网络服务：须遵守 AGPL 第 13 条，向使用者提供相应源码。
- 如需在闭源商业产品中使用，或无法遵守 AGPL 条款，请联系
  `tang30000@163.com` 获取替代授权。

社区版本始终以 AGPL-3.0-only 发布。贡献者再授权条款参见
[CONTRIBUTING.md](CONTRIBUTING.md)，替代授权因此可覆盖完整代码库。
第三方 Go 模块的许可证参见 [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)。
