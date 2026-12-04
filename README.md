# GoPHP

[![License: AGPL-3.0-only](https://img.shields.io/badge/License-AGPL--3.0--only-blue.svg)](LICENSE)

GoPHP 是一个**用 Go 从零实现的 PHP 解释器**（兼容目标 PHP 7.4）。它不依赖
PHP-FPM 或 Zend Engine：自带词法分析器、Pratt 语法分析器、AST 求值器、
内置 HTTP 服务器和常用 PHP 扩展，编译出来就是一个二进制文件。

> GoPHP 与 The PHP Group 无关联，不包含任何 PHP / Zend Engine 源码。
> "PHP" 是 The PHP Group 的商标。

## 它能跑什么

开发期间用真实 PHP 应用做过验证（含数据库、路由重写、会话、文件上传）：

- WordPress 5.x（含 `/wp-json/` REST 重写）
- Laravel / Lumen（Blade 模板、Eloquent、登录与 JWT）
- MediaWiki 1.35 / 1.39（安装器与扩展）
- BookStack、Koel、Adminer、h2cms 等

这些第三方应用**不在本仓库中**，请自行下载后放到 web root（`./www/`）。

## 主要特性

- 手写 Lexer + Parser，支持 HTML/PHP 混排、命名空间、trait、接口、
  生成器、闭包与引用、异常、魔术方法
- 近 900 个内置函数注册项，覆盖 Core/standard、pcre、mbstring、openssl、
  curl、hash、filter、ctype、json、xml/dom、zip、exif、intl、APCu、
  mysqli、PDO、session、gd 等扩展
- 内置 HTTP 服务器：front-controller fallback、WordPress REST 重写、
  文件上传、Cookie/Session、`php://input`、HTTP 响应头
- CLI 执行、交互式 REPL、`php.ini` 配置、AST 缓存、pprof 端点
- 纯 Go、单二进制、无 CGO 依赖

## 快速开始

不想自己编译？[Releases](https://github.com/tang30000/gophp/releases) 提供
Windows / Linux 的 amd64、arm64 预编译二进制，下载后可用随附的 `SHA256SUMS.txt`
校验：

```sh
# Windows
gophp-windows-amd64.exe version

# Linux
chmod +x gophp-linux-amd64
./gophp-linux-amd64 version
```

从源码构建（需要 Go 1.24+）：

```sh
git clone https://github.com/tang30000/gophp.git
cd gophp
go build -o gophp ./cmd/gophp      # 或: make build
```

执行 PHP 文件：

```sh
echo '<?php echo "Hello from GoPHP\n";' > hello.php
./gophp hello.php
```

交互式 REPL（不带参数启动）：

```sh
./gophp
```

启动内置 HTTP 服务器。web root 是**当前目录下的 `www/`**，首次启动会自动
创建 `gophp_system/` 和 `gophp_system/config/php.ini`：

```sh
mkdir -p www
echo "<?php echo 'Hello from GoPHP';" > www/index.php
./gophp -S localhost:8080
# 打开 http://localhost:8080/
```

其他用法：

```sh
./gophp version                          # 版本信息
./gophp -d display_errors=On script.php  # 覆盖 php.ini 配置
```

服务器模式下 pprof 端点运行在 `http://localhost:6060/debug/pprof/`。

## 基本用法

### 命令行脚本

新建 `demo.php`：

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

输出：

```text
Hello, world!
1 x 2 = 2
2 x 2 = 4
3 x 2 = 6
count=3 json=[1,2,3]
```

HTML 与 PHP 可以混排，`<?php ... ?>` 之外的内容原样输出：

```php
<h1><?php echo $title; ?></h1>
```

### Web 请求

把 `www/index.php` 写成：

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

启动后访问：

```sh
./gophp -S localhost:8080
curl "http://localhost:8080/?name=tang"
```

返回类似 `{"method":"GET","name":"tang","query":"name=tang","time":"..."}`。

可用超全局变量：`$_GET`、`$_POST`、`$_SERVER`、`$_COOKIE`、`$_FILES`、
`$_SESSION`（`session_start()` 之后）、`$GLOBALS`；原始请求体用
`file_get_contents("php://input")` 读取，`header()` 设置的响应头会传回客户端。

### 数据库

```php
<?php
$pdo = new PDO("mysql:host=127.0.0.1;dbname=test", "user", "pass");
foreach ($pdo->query("SELECT id, name FROM users") as $row) {
    echo $row["id"], "\t", $row["name"], "\n";
}
```

也可以改用 `mysqli`（`new mysqli(...)` / `mysqli_query`）。连接信息按实际环境修改；
连接池大小、空闲连接与超时在首次启动生成的 `gophp_system/config/php.ini` 的
`[pdo]` / `[mysqli]` 段配置。

### 常用命令

| 命令 | 作用 |
|---|---|
| `gophp script.php` | 执行 PHP 文件 |
| `gophp`（无参数） | 交互式 REPL |
| `gophp -S addr:port` | 启动内置 HTTP 服务器（web root 为 `./www/`） |
| `gophp -d key=value ...` | 覆盖 php.ini 配置，可重复 |
| `gophp version` | 版本信息 |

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
go test ./...      # 或: make test
```

## 兼容性边界

GoPHP 实现的是 PHP 7.4 的一个**实用子集**，不是 100% 兼容 PHP 官方行为：
部分 PHP 8 语法、少数扩展的边缘行为可能缺失或有差异。目标是让真实应用
能跑起来，而不是逐条通过 PHP 官方测试套件。遇到不兼容，欢迎用真实应用的
最小复现提交 issue。

## 贡献

见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

**AGPL-3.0-only** — Copyright (C) 2026 tang30000，详见 [LICENSE](LICENSE)
与 [NOTICE](NOTICE)。

- 个人使用、研究、教育、评估：免费，无需额外许可。
- 商用 / 网络服务：需遵守 AGPL 第 13 节，向使用者提供对应源码。
- 若需在闭源商业产品中使用，或无法遵守 AGPL，请联系
  `tang30000@163.com` 获取替代授权。

社区版始终保持 AGPL-3.0-only；贡献者再授权条款见
[CONTRIBUTING.md](CONTRIBUTING.md)，因此替代授权可覆盖整个代码库。
第三方 Go 模块的许可证见 [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)。
