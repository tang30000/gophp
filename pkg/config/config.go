package config

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GetErrorWriter returns the writer for PHP error_log() output.
// Controlled by the "error_log" php.ini directive:
//   - "" (empty/default): write to stderr (console) — best for development
//   - "daily":            write to gophp_system/logs/php_error_YYYY-MM-DD.log (date rotation)
//   - "/path/to/file":    write to the specified file
func GetErrorWriter() io.Writer {
	errorWriterMu.Lock()
	defer errorWriterMu.Unlock()

	cfg := Get()
	dest := cfg.GetValue("error_log")

	// Detect config change — if the ini value changed, reset writer
	if dest != errorWriterDest {
		if errorWriterFile != nil {
			errorWriterFile.Close()
			errorWriterFile = nil
		}
		errorWriter = nil
		errorWriterDate = ""
		errorWriterDest = dest
	}

	switch {
	case dest == "" || dest == "stderr":
		// Default: console output for easy debugging
		if errorWriter == nil {
			errorWriter = os.Stderr
		}
		return errorWriter

	case dest == "daily":
		// Date-rotating log files
		today := time.Now().Format("2006-01-02")
		if errorWriter != nil && errorWriterDate == today {
			return errorWriter
		}
		if errorWriterFile != nil {
			errorWriterFile.Close()
		}
		logDir := "gophp_system/logs"
		os.MkdirAll(logDir, 0700)
		f, err := os.OpenFile(filepath.Join(logDir, "php_error_"+today+".log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			errorWriter = os.Stderr
			errorWriterFile = nil
		} else {
			errorWriter = f
			errorWriterFile = f
		}
		errorWriterDate = today
		return errorWriter

	default:
		// Specific file path
		if errorWriter != nil {
			return errorWriter
		}
		dir := filepath.Dir(dest)
		os.MkdirAll(dir, 0700)
		f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			errorWriter = os.Stderr
		} else {
			errorWriter = f
			errorWriterFile = f
		}
		return errorWriter
	}
}

var (
	errorWriter     io.Writer
	errorWriterFile *os.File
	errorWriterDate string
	errorWriterDest string
	errorWriterMu   sync.Mutex
)

// Config holds the global configuration settings
type Config struct {
	settings map[string]string
	mu       sync.RWMutex
	AppRoot  string
	WebRoot  string
}

var globalConfig *Config
var once sync.Once

// Get returns the singleton configuration instance
func Get() *Config {
	once.Do(func() {
		globalConfig = &Config{
			settings: make(map[string]string),
		}
	})
	return globalConfig
}

// Load reads and parses a php.ini style configuration file
// Support standard PHP ini format:
// key = value
// ; comment
func (c *Config) Load(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	c.mu.Lock()
	defer c.mu.Unlock()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		line = strings.TrimSpace(line)

		// Skip empty lines and comments
		// PHP ini comments start with ;
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}

		// Parse key = value
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.ToLower(strings.TrimSpace(parts[0]))
			value := strings.TrimSpace(parts[1])

			// Remove inline comments if any (simple check)
			if idx := strings.Index(value, ";"); idx != -1 {
				value = strings.TrimSpace(value[:idx])
			}

			// Handle quoted strings if present (basic)
			value = strings.Trim(value, "\"")
			value = strings.Trim(value, "'")

			c.settings[key] = value
		}
	}

	return scanner.Err()
}

// phpDefaults contains standard PHP default ini values
// These are used when a key is not set in php.ini or environment variables
var phpDefaults = map[string]string{
	"file_uploads":               "1",
	"upload_max_filesize":        "2M",
	"post_max_size":              "8M",
	"max_file_uploads":           "20",
	"memory_limit":               "128M",
	"max_execution_time":         "30",
	"max_input_time":             "60",
	"default_charset":            "UTF-8",
	"default_mimetype":           "text/html",
	"display_errors":             "0",
	"error_reporting":            "32767",
	"log_errors":                 "0",
	"short_open_tag":             "1",
	"precision":                  "14",
	"serialize_precision":        "-1",
	"output_buffering":           "4096",
	"allow_url_fopen":            "1",
	"date.timezone":              "UTC",
	"session.name":               "PHPSESSID",
	"session.use_cookies":        "1",
	"session.use_only_cookies":   "1",
	"session.gc_maxlifetime":     "1440",
	"mbstring.language":          "neutral",
	"mbstring.internal_encoding": "",
}

// GetValue returns a configuration string value
// Priority: Environment Variable (GOPHP_KEY) > php.ini > PHP defaults
func (c *Config) GetValue(key string) string {
	// 1. Check Environment Variable
	// Convert key like "display_errors" or "date.timezone" to GOPHP_DISPLAY_ERRORS or GOPHP_DATE_TIMEZONE
	envKey := "GOPHP_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
	if envVal := os.Getenv(envKey); envVal != "" {
		return envVal
	}

	// 2. Check php.ini
	c.mu.RLock()
	val, ok := c.settings[strings.ToLower(key)]
	c.mu.RUnlock()
	if ok {
		return val
	}

	// 3. Check PHP defaults
	if def, ok := phpDefaults[strings.ToLower(key)]; ok {
		return def
	}
	return ""
}

// Set updates a configuration value manually (e.g. from CLI -d)
func (c *Config) Set(key, value string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.settings[strings.ToLower(key)] = value
}

// GetBool returns a configuration boolean value
// PHP ini conventions: "On", "1", "True", "Yes" -> true
func (c *Config) GetBool(key string) bool {
	val := strings.ToLower(c.GetValue(key))
	return val == "on" || val == "1" || val == "true" || val == "yes"
}

// GetInt returns a configuration integer value
func (c *Config) GetInt(key string) int {
	val := c.GetValue(key)
	i, _ := strconv.Atoi(val)
	return i
}

// GetUint64 returns a configuration uint64 value
func (c *Config) GetUint64(key string) uint64 {
	val := c.GetValue(key)
	u, _ := strconv.ParseUint(val, 10, 64)
	return u
}

// Initialize ensures all required gophp_system directories exist
// Initialize ensures all required gophp_system directories exist and are secured
func (c *Config) Initialize(rootDir string) error {
	c.AppRoot = rootDir
	c.WebRoot = filepath.Join(rootDir, "www")

	systemRoot := filepath.Join(rootDir, "gophp_system")
	dirs := []string{
		systemRoot,
		filepath.Join(systemRoot, "sessions"),
		filepath.Join(systemRoot, "config"),
		filepath.Join(systemRoot, "logs"),
		filepath.Join(systemRoot, "cache"),
		filepath.Join(systemRoot, "tmp"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		ensureIndexHtml(dir)
		ensureHtaccess(dir)
	}

	// Ensure WebRoot exists
	if err := os.MkdirAll(c.WebRoot, 0755); err != nil {
		return err
	}
	// ensureIndexHtml(c.WebRoot) // Optional: create a default index if missing? Maybe not for www.

	return nil
}

func ensureIndexHtml(dir string) {
	indexPath := filepath.Join(dir, "index.html")
	if _, err := os.Stat(indexPath); os.IsNotExist(err) {
		content := []byte("<html><body bgcolor=\"white\"><center><h1>403 Forbidden</h1></center></body></html>")
		os.WriteFile(indexPath, content, 0644)
	}
}

func ensureHtaccess(dir string) {
	htPath := filepath.Join(dir, ".htaccess")
	if _, err := os.Stat(htPath); os.IsNotExist(err) {
		content := []byte("Deny from all")
		os.WriteFile(htPath, content, 0644)
	}
}
