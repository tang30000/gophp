# GoPHP

**English** | [简体中文](README.zh-CN.md)

<p align="center">
  <img src="assets/gophp-logo.jpg" alt="GoPHP Logo" width="280">
</p>

[![License: AGPL-3.0-only](https://img.shields.io/badge/License-AGPL--3.0--only-blue.svg)](LICENSE)

GoPHP is a PHP interpreter implemented independently in Go, targeting PHP 7.4
compatibility. It does not depend on PHP-FPM or the Zend Engine: the lexer,
Pratt parser, AST evaluator, HTTP server and common extensions are built in,
and the build produces a single executable.

> GoPHP is an independent implementation and is not affiliated with The PHP
> Group. It contains no source code from PHP or the Zend Engine. "PHP" is a
> trademark of The PHP Group.

## Compatibility Verification

The following applications have been verified in the development environment,
covering database access, URL rewriting, session management and file uploads:

- WordPress 5.x (including `/wp-json/` REST rewriting)
- Laravel / Lumen (Blade templates, Eloquent, authentication and JWT)
- MediaWiki 1.35 / 1.39 (installer and extensions)
- BookStack, Koel, Adminer, h2cms, etc.

These are third-party projects and are **not included in this repository**.
Deploy them to the web root (`./www/`) when running them.

## Key Features

- In-house lexer and Pratt parser with support for mixed HTML/PHP, namespaces,
  traits, interfaces, generators, closures and references, exceptions and
  magic methods
- Close to 900 registered built-in functions covering Core/standard, pcre,
  mbstring, openssl, curl, hash, filter, ctype, json, xml/dom, zip, exif,
  intl, APCu, mysqli, PDO, session, gd and other extensions
- Built-in HTTP server: front-controller fallback, WordPress REST rewriting,
  file uploads, Cookie/Session, `php://input`, HTTP response headers
- CLI execution, interactive REPL, `php.ini` configuration, AST caching and a
  pprof endpoint
- Pure Go implementation, single binary, no CGO dependency

## Quick Start

[Releases](https://github.com/tang30000/gophp/releases) provides prebuilt
amd64 and arm64 binaries for Windows and Linux. Verify downloads with the
accompanying `SHA256SUMS.txt`:

```sh
# Windows
gophp-windows-amd64.exe version

# Linux
chmod +x gophp-linux-amd64
./gophp-linux-amd64 version
```

Building from source (requires Go 1.24 or later):

```sh
git clone https://github.com/tang30000/gophp.git
cd gophp
go build -o gophp ./cmd/gophp      # equivalent: make build
```

Executing a PHP script:

```sh
echo '<?php echo "Hello from GoPHP\n";' > hello.php
./gophp hello.php
```

Interactive REPL (start without arguments):

```sh
./gophp
```

Starting the built-in HTTP server. The web root is **`www/` under the current
directory**; the first start creates `gophp_system/` and
`gophp_system/config/php.ini`:

```sh
mkdir -p www
echo "<?php echo 'Hello from GoPHP';" > www/index.php
./gophp -S localhost:8080
# Visit http://localhost:8080/
```

Other commands:

```sh
./gophp version                          # version information
./gophp -d display_errors=On script.php  # override a php.ini setting
```

In server mode, the pprof endpoint listens on
`http://localhost:6060/debug/pprof/`.

## Basic Usage

### Command-line Scripts

Save the following example as `demo.php`:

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

Expected output:

```text
Hello, world!
1 x 2 = 2
2 x 2 = 4
3 x 2 = 6
count=3 json=[1,2,3]
```

Mixed HTML and PHP is supported; content outside the `<?php ... ?>` tags is
passed through unchanged:

```php
<h1><?php echo $title; ?></h1>
```

### Web Requests

Replace `www/index.php` with:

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

Start the server and issue a request:

```sh
./gophp -S localhost:8080
curl "http://localhost:8080/?name=tang"
```

Example response:

```json
{"method":"GET","name":"tang","query":"name=tang","time":"..."}
```

Supported superglobals include `$_GET`, `$_POST`, `$_SERVER`, `$_COOKIE`,
`$_FILES`, `$_SESSION` (available after calling `session_start()`) and
`$GLOBALS`. The raw request body can be read with
`file_get_contents("php://input")`; headers set with `header()` are returned
to the client.

### Databases

```php
<?php
$pdo = new PDO("mysql:host=127.0.0.1;dbname=test", "user", "pass");
foreach ($pdo->query("SELECT id, name FROM users") as $row) {
    echo $row["id"], "\t", $row["name"], "\n";
}
```

The `mysqli` extension is also available (`new mysqli(...)` /
`mysqli_query`). Adjust the connection parameters to match your environment;
connection pool size, idle connections and timeouts are configured in the
`[pdo]` / `[mysqli]` sections of `gophp_system/config/php.ini`, which is
generated on first start.

### Common Commands

| Command | Description |
|---|---|
| `gophp script.php` | Execute a PHP script |
| `gophp` (no arguments) | Start the interactive REPL |
| `gophp -S addr:port` | Start the built-in HTTP server (web root: `./www/`) |
| `gophp -d key=value ...` | Override `php.ini` settings; may be repeated |
| `gophp version` | Print version information |

## Directory Structure

| Path | Contents |
|---|---|
| `cmd/gophp/` | Entry point: CLI / HTTP server / REPL |
| `pkg/token`, `pkg/lexer`, `pkg/parser`, `pkg/ast` | Front end |
| `pkg/object` | Value system, scopes and references |
| `pkg/evaluator` | AST evaluator, built-in functions and built-in classes |
| `pkg/server` | HTTP server and request handling |
| `pkg/pdo`, `pkg/mysqli`, `pkg/session`, `pkg/apcu`, `pkg/sys`, `pkg/utils`, `pkg/config` | Extensions and infrastructure |

## Testing

```sh
go test ./...      # equivalent: make test
```

## Compatibility Notes

GoPHP implements a **practical subset** of PHP 7.4; it is not a complete
reproduction of official PHP behavior. Some PHP 8 syntax and edge-case
behavior of a few extensions may be missing or differ. The project aims to
support real-world applications rather than to pass the official PHP test
suite item by item. If you encounter an incompatibility, please provide a
minimal reproduction based on a real application and open an Issue.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for the contribution process and
guidelines.

## License

**AGPL-3.0-only** — Copyright (C) 2026 tang30000. See [LICENSE](LICENSE) and
[NOTICE](NOTICE).

- Personal use, research, education and evaluation: free of charge, with no
  separate permission required.
- Commercial use and network services: Section 13 of the AGPL applies; the
  corresponding source code must be made available to users.
- For use in closed-source commercial products, or if AGPL compliance is not
  possible, contact `tang30000@163.com` to request an alternative license.

The community edition is always distributed under AGPL-3.0-only. The
contributor relicensing grant is described in
[CONTRIBUTING.md](CONTRIBUTING.md), so an alternative license can cover the
entire codebase. Licenses of third-party Go modules are listed in
[THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).
