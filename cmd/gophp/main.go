package main

import (
	"flag"
	"fmt"
	"github.com/tang30000/gophp/pkg/config"
	"github.com/tang30000/gophp/pkg/evaluator"
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/repl"
	"github.com/tang30000/gophp/pkg/server"
	"net/http"
	_ "net/http/pprof"
	"os"
	"path/filepath"
	"strings"
)

type defineFlag []string

func (i *defineFlag) String() string { return "defines" }
func (i *defineFlag) Set(value string) error {
	*i = append(*i, value)
	return nil
}

func main() {
	serverAddr := flag.String("S", "", "Run built-in web server at addr:port (e.g. localhost:8181)")
	var dFlags defineFlag
	flag.Var(&dFlags, "d", "Define configuration entry (key=value)")

	flag.Parse()

	// Apply -d flags to override ini settings
	for _, kv := range dFlags {
		parts := strings.SplitN(kv, "=", 2)
		if len(parts) == 2 {
			config.Get().Set(parts[0], parts[1])
		} else {
			config.Get().Set(kv, "1") // Default to 1 if no =
		}
	}

	args := flag.Args()

	// Handle 'version' command
	if len(args) > 0 && args[0] == "version" {
		fmt.Printf("%s version %s\n", config.Name, config.Version)
		fmt.Printf("Git commit: %s\n", config.GitCommit)
		fmt.Printf("Build time: %s\n", config.BuildTime)
		return
	}

	// Start built-in web server if -S is provided
	if *serverAddr != "" {
		// Only initialize system directories in server mode
		initSystemDirectories()

		// Start pprof server for performance profiling
		go func() {
			fmt.Println("pprof server started on http://localhost:6060/debug/pprof/")
			http.ListenAndServe("localhost:6060", nil)
		}()

		rootDir, _ := os.Getwd()
		srv := server.New(*serverAddr, rootDir)
		if err := srv.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "Server error: %s\n", err)
			os.Exit(1)
		}
		return
	}

	// 如果提供了命令行参数，则尝试解析并执行文件
	if len(args) > 0 {
		filename := args[0]

		eval := evaluator.New()
		defer eval.Cleanup()
		eval.RootDir = "" // CLI mode: no sandbox restriction
		// CLI mode: no sandbox restriction
		env := object.NewEnvironment()
		evaluator.RegisterBuiltinClasses(env)
		evaluator.RegisterDOMClassesImpl(eval, env)
		evaluator.RegisterReflectionClasses(eval, env)

		// 初始化超全局变量
		eval.SetupSuperglobals(env, filename)

		evaluated := eval.ProcessExecution(filename, env, os.Stdout)
		if evaluated != nil && evaluated.Type() == object.ERROR_OBJ {
			msg := evaluated.Inspect()
			fmt.Fprintf(os.Stderr, "\nFatal error: %s\n", msg)
			os.Exit(1)
		}
		return
	}

	fmt.Printf("%s v%s - A lightweight PHP interpreter in Go\n", config.Name, config.Version)
	fmt.Println("Type 'exit' to quit")
	fmt.Println()

	repl.Start(os.Stdin, os.Stdout)
}

func initSystemDirectories() {
	rootDir, _ := os.Getwd()
	if err := config.Get().Initialize(rootDir); err != nil {
		fmt.Printf("Warning: Failed to initialize system directories: %v\n", err)
	}

	// Initialize php.ini if not exists
	configPath := filepath.Join(rootDir, "gophp_system", "config", "php.ini")
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		defaultConfig := "; GoPHP Configuration File\n" +
			"\n[Core]\n" +
			"; Enable or disable error reporting\n" +
			"display_errors = On\n" +
			"\n" +
			"; Where to log PHP error_log() output\n" +
			";   (empty)  = write to console stderr (default, for development)\n" +
			";   daily    = write to gophp_system/logs/php_error_YYYY-MM-DD.log\n" +
			";   filepath = write to the specified file\n" +
			"error_log =\n" +
			"\n" +
			"; Decides whether GoPHP may expose that it is installed on the server\n" +
			"expose_php = On\n" +
			"\n" +
			"[FileUploads]\n" +
			"; Whether to allow HTTP file uploads\n" +
			"file_uploads = On\n" +
			"\n" +
			"; Maximum allowed size for uploaded files\n" +
			"upload_max_filesize = 100M\n" +
			"\n" +
			"; Maximum size of POST data that PHP will accept\n" +
			"post_max_size = 108M\n" +
			"\n" +
			"; Maximum number of files that can be uploaded via a single request\n" +
			"max_file_uploads = 20\n" +
			"\n" +
			"; Default timezone\n" +
			"date.timezone = UTC\n" +
			"\n" +
			"[gophp.engine]\n" +
			"; 引擎模式：0=AST解释, 1=Bytecode虚拟机 (未来开启)\n" +
			"engine.mode = 0\n" +
			"\n" +
			"[opcache]\n" +
			"; 全局开关\n" +
			"opcache.enable = 1\n" +
			"\n" +
			"[pdo]\n" +
			"pdo.max_open_conns = 100\n" +
			"pdo.max_idle_conns = 10\n" +
			"pdo.max_lifetime = 3600\n" +
			"\n" +
			"[mysqli]\n" +
			"; 连接池配置\n" +
			"mysqli.max_open_conns = 100\n" +
			"mysqli.max_idle_conns = 10\n" +
			"mysqli.max_lifetime = 3600\n" +
			"\n" +
			"; 查询超时（秒）\n" +
			"mysqli.query_timeout = 30\n" +
			"\n" +
			"; MYSQLI_STORE_RESULT 模式下最大缓冲行数\n" +
			"mysqli.max_buffered_rows = 10000\n" +
			"\n" +
			"opcache.enable_cli = 1\n" +
			"\n" +
			"; 性能深度优化 (统筹设计)\n" +
			"; 0: 仅缓存 AST (当前阶段)\n" +
			"; 1: 缓存并持久化 Bytecode (.goc 后缀)\n" +
			"opcache.optimization_level = 0\n" +
			"\n" +
			"; 自动编译：开启后，如果检测到源码更新，自动生成新的字节码文件\n" +
			"opcache.file_cache_fallback = 1\n" +
			"\n" +
			"[Session]\n" +
			"; Name of the session (used as cookie name)\n" +
			"session.name = PHPSESSID\n" +
			"\n" +
			"; Whether to use cookies for session ID management\n" +
			"session.use_cookies = 1\n" +
			"\n" +
			"; Whether to use ONLY cookies for session ID management\n" +
			"session.use_only_cookies = 1\n" +
			"\n" +
			"; Maximum number of sessions allowed in memory\n" +
			"session.max_count = 50000\n" +
			"\n" +
			"; Maximum memory (in bytes) allowed for sessions (0 for auto-detect)\n" +
			"session.memory_limit = 0\n" +
			"\n" +
			"; Lifetime in seconds for session garbage collection\n" +
			"session.gc_maxlifetime = 1440\n"
		os.WriteFile(configPath, []byte(defaultConfig), 0644)
	}

	// Load configuration
	if err := config.Get().Load(configPath); err != nil {
		fmt.Printf("Warning: Failed to load config: %v\n", err)
	}
}
