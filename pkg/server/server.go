package server

import (
	"bytes"
	"fmt"
	"github.com/tang30000/gophp/pkg/config"
	"github.com/tang30000/gophp/pkg/evaluator"
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/session"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Server represents the built-in development server for GoPHP
type Server struct {
	addr           string
	root           string
	sessionManager *session.Manager
}

// New creates a new Server instance
func New(addr string, root string) *Server {
	// Initialize session system with configuration

	// Read session storage limits from config
	maxCount := config.Get().GetInt("session.max_count")
	if maxCount == 0 {
		maxCount = 50000 // Default fallback
	}
	rssLimit := config.Get().GetUint64("session.memory_limit")

	storage := session.NewStorage(maxCount, rssLimit)

	// session.save_path is now internal and fixed to gophp_system/sessions
	savePath := filepath.Join(config.Get().AppRoot, "gophp_system", "sessions")

	gcLifetimeSec := config.Get().GetInt("session.gc_maxlifetime")
	if gcLifetimeSec == 0 {
		gcLifetimeSec = 1440
	}
	gcLifetime := time.Duration(gcLifetimeSec) * time.Second

	manager, _ := session.NewManager(storage, savePath, gcLifetime)

	return &Server{
		addr:           addr,
		root:           config.Get().WebRoot,
		sessionManager: manager,
	}
}

// Start begins listening for HTTP requests
func (s *Server) Start() error {
	// Clean stale temp files on startup and periodically
	tmpDir := filepath.Join(config.Get().AppRoot, "gophp_system", "tmp")
	cleanTempDir(tmpDir, time.Hour)
	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			cleanTempDir(tmpDir, time.Hour)
		}
	}()

	http.HandleFunc("/", s.handleRequest)
	fmt.Printf("GoPHP Development Server started on http://%s\n", s.addr)
	fmt.Printf("Document root is %s\n", s.root)
	fmt.Println("Press Ctrl+C to stop.")
	return http.ListenAndServe(s.addr, nil)
}

// cleanTempDir removes .tmp files older than maxAge from the given directory.
// It also removes empty req_* subdirectories left by crashed requests.
func cleanTempDir(dir string, maxAge time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	cleaned := 0
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			fullPath := filepath.Join(dir, entry.Name())
			if entry.IsDir() && strings.HasPrefix(entry.Name(), "req_") {
				// Stale per-request temp directory
				os.RemoveAll(fullPath)
				cleaned++
			} else if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".tmp") {
				os.Remove(fullPath)
				cleaned++
			}
		}
	}
	if cleaned > 0 {
		fmt.Printf("Cleaned %d stale temp file(s) from %s\n", cleaned, dir)
	}
}

func (s *Server) handleRequest(w http.ResponseWriter, r *http.Request) {

	// expose_php: Inject server signature if enabled
	if config.Get().GetBool("expose_php") {
		w.Header().Set("X-Powered-By", "GoPHP")
	}

	// Security: Normalize path for checks
	pathLower := strings.ToLower(r.URL.Path)

	// 1. Block access to system directory
	if strings.Contains(pathLower, "/gophp_system/") {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}

	// 2. Block path traversal attempts that escape the web root (www directory).
	// System files like gophp.exe, go.mod, *.go live in the parent directory;
	// any file within www/ is a legitimate web resource and should never be blocked.
	resolvedPath := filepath.Clean(filepath.Join(s.root, r.URL.Path))
	if !strings.HasPrefix(resolvedPath, s.root) {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}

	// WordPress REST API URL rewrite: /subdir/wp-json/route → /subdir/index.php?rest_route=/route
	// WordPress requires the rest_route query parameter to dispatch REST requests.
	// Without pretty permalinks, WordPress's own rewrite rules won't match wp-json paths,
	// so we inject the parameter at the server level (like Apache/Nginx rewrite rules).
	if idx := strings.Index(r.URL.Path, "/wp-json"); idx >= 0 {
		prefix := r.URL.Path[:idx]
		rest := r.URL.Path[idx+len("/wp-json"):]
		if rest == "" || rest == "/" {
			rest = "/"
		}
		r.URL.Path = prefix + "/index.php"
		q := r.URL.Query()
		q.Set("rest_route", rest)
		r.URL.RawQuery = q.Encode()
	}

	// Root path resolution
	path := filepath.Join(s.root, r.URL.Path)

	// Directory index support
	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		// Redirect to add trailing slash (like Apache/Nginx).
		// Without this, browser relative URL resolution breaks:
		// (cleaned comment)
		// (cleaned comment)
		if !strings.HasSuffix(r.URL.Path, "/") {
			target := r.URL.Path + "/"
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return
		}
		path = filepath.Join(path, "index.php")
	}

	// Static file serving for non-PHP files (case-insensitive check)
	if strings.ToLower(filepath.Ext(path)) != ".php" {
		fileInfo, err := os.Stat(path)
		if os.IsNotExist(err) {
			// Front controller fallback: if file doesn't exist, try nearest index.php
			// This is the general-purpose equivalent of Apache FallbackResource / Nginx try_files
			if fallback := s.findFrontController(r.URL.Path); fallback != "" {
				path = fallback
				// Fall through to PHP execution below
			} else {
				http.NotFound(w, r)
				return
			}
		} else {
			// Serve static files manually to avoid Go auto-adding charset=utf-8
			data, err := os.ReadFile(path)
			if err != nil {
				http.Error(w, "500 Internal Server Error", http.StatusInternalServerError)
				return
			}
			// Set Content-Type by extension, without charset (matches PHP behavior)
			ct := mimeByExt(filepath.Ext(path))
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			// Set Last-Modified for caching
			w.Header().Set("Last-Modified", fileInfo.ModTime().UTC().Format(http.TimeFormat))
			w.Write(data)
			return
		}
	}

	// Check if PHP file exists before processing
	if _, err := os.Stat(path); os.IsNotExist(err) {
		// Front controller fallback for .php paths that don't exist
		if fallback := s.findFrontController(r.URL.Path); fallback != "" {
			path = fallback
		} else {
			http.NotFound(w, r)
			return
		}
	}

	// Initialize environment
	env := object.NewEnvironment()
	evaluator.RegisterBuiltinClasses(env)

	// Evaluate program with output captured to buffer
	e := evaluator.New()
	defer e.Cleanup()
	evaluator.RegisterDOMClassesImpl(e, env)
	evaluator.RegisterZipArchiveClass(env, e)
	evaluator.RegisterReflectionClasses(e, env)
	e.SessionManager = s.sessionManager
	e.Request = r
	e.RootDir = s.root

	// Compute SCRIPT_NAME from the resolved PHP file path.
	// When front controller fallback is used, `path` points to index.php,
	// not the original URL. SCRIPT_NAME must reflect the actual script so that
	// frameworks like Lumen/Laravel can compute the correct route via getPathInfo().
	scriptName := r.URL.Path
	if path != filepath.Join(s.root, r.URL.Path) {
		// Front controller fallback was used; compute script name from resolved path
		rel, err := filepath.Rel(s.root, path)
		if err == nil {
			scriptName = "/" + filepath.ToSlash(rel)
		}
	}
	e.SetupSuperglobals(env, scriptName)

	// Execute with 30-second timeout
	type evalResult struct {
		output    []byte
		evaluated object.Object
	}
	resultCh := make(chan evalResult, 1)

	var buf bytes.Buffer
	go func() {
		defer func() {
			if r := recover(); r != nil {
				stackBuf := make([]byte, 8192)
				n := runtime.Stack(stackBuf, false)
				panicMsg := fmt.Sprintf("[PANIC] %v\n%s\n", r, string(stackBuf[:n]))
				fmt.Fprintf(os.Stderr, "%s", panicMsg)
				// Also write to file for easy reading
				os.WriteFile(filepath.Join(s.root, "panic_log.txt"), []byte(panicMsg), 0644)
				resultCh <- evalResult{output: []byte(fmt.Sprintf("Internal Server Error: %v", r)), evaluated: nil}
			}
		}()
		start := time.Now()
		if dbg, err := os.OpenFile(filepath.Join(s.root, "timing_debug.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644); err == nil {
			fmt.Fprintf(dbg, "[EVAL-START] %s?%s at %s\n", r.URL.Path, r.URL.RawQuery, start.Format("15:04:05.000"))
			dbg.Close()
		}
		evaluated := e.ProcessExecution(path, env, &buf)
		elapsed := time.Since(start)
		if dbg, err := os.OpenFile(filepath.Join(s.root, "timing_debug.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644); err == nil {
			fmt.Fprintf(dbg, "[EVAL-DONE] %s?%s took %s, result type=%v, buf size=%d\n", r.URL.Path, r.URL.RawQuery, elapsed, evaluated.Type(), buf.Len())
			dbg.Close()
		}
		resultCh <- evalResult{output: buf.Bytes(), evaluated: evaluated}
	}()

	select {
	case res := <-resultCh:
		// Apply PHP headers set via header() calls
		hasContentType := false
		for key, vals := range e.ResponseHeaders {
			for i, val := range vals {
				if strings.EqualFold(key, "Set-Cookie") {
					w.Header().Add(key, val)
				} else {
					if i == 0 {
						w.Header().Set(key, val)
					} else {
						w.Header().Add(key, val)
					}
				}
			}
			if strings.EqualFold(key, "Content-Type") {
				hasContentType = true
			}
		}

		// Cookies are now set via ResponseHeaders["Set-Cookie"] directly

		// Default Content-Type to text/html if PHP didn't set one
		if !hasContentType {
			w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		}

		// If there's a fatal error and display_errors is on, append it to output
		// BEFORE setting Content-Length, so the length is accurate
		output := res.output
		if res.evaluated != nil && res.evaluated.Type() == object.ERROR_OBJ {
			if config.Get().GetBool("display_errors") {
				ct := w.Header().Get("Content-Type")
				if strings.Contains(ct, "text/html") {
					msg := res.evaluated.Inspect()
					errBytes := []byte(fmt.Sprintf("Fatal error: %s in %s\n", msg, r.URL.Path))
					output = append(output, errBytes...)
				}
			}
		}

		// Set Content-Length to disable chunked transfer
		w.Header().Set("Content-Length", strconv.Itoa(len(output)))

		// Apply HTTP status code if set
		if e.ResponseStatusCode > 0 {
			w.WriteHeader(e.ResponseStatusCode)
		}

		w.Write(output)

	case <-time.After(30 * time.Second):
		// Timeout: return a fixed error page. Do NOT read buf (goroutine may still be writing).
		fmt.Fprintf(os.Stderr, "GoPHP: Request timed out after 30s: %s?%s\n", r.URL.Path, r.URL.RawQuery)
		errPage := fmt.Sprintf("<html><body><b>Fatal error</b>: Maximum execution time of 30 seconds exceeded in %s?%s</body></html>\n", r.URL.Path, r.URL.RawQuery)
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(errPage)))
		w.WriteHeader(http.StatusGatewayTimeout)
		w.Write([]byte(errPage))
	}

	// Post-evaluation: Sync $_SESSION back to manager if session was started
	if e.SessionID != "" && s.sessionManager != nil {
		if sessObj, ok := env.Get("$_SESSION"); ok {
			if hash, ok := sessObj.(*object.Hash); ok {
				data := make(map[string]interface{})
				for _, pair := range hash.Data.Pairs {
					k := evaluator.ObjectToRawKey(pair.Key)
					data[k] = evaluator.ObjectToRaw(pair.Value)
				}
				sess := &session.Session{
					ID:         e.SessionID,
					Data:       data,
					LastAccess: time.Now(),
				}
				s.sessionManager.Set(sess)
				s.sessionManager.SaveAsync(sess)
			}
		}
	}
}

// findFrontController walks up the URL path to find the nearest index.php.
// This implements the standard PHP front controller pattern used by WordPress,
// Laravel, Symfony, etc. Equivalent to Apache FallbackResource / Nginx try_files.
// Example: /wordpress551/wp-json/wp/v2/posts → /wordpress551/index.php
func (s *Server) findFrontController(urlPath string) string {
	// Walk up the path segments looking for index.php
	dir := urlPath
	for {
		// Try index.php in current directory
		candidate := filepath.Join(s.root, dir, "index.php")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}

		// Move up one directory
		parent := filepath.Dir(dir)
		if parent == dir || parent == "." {
			break // reached root
		}
		dir = parent
	}
	return "" // no front controller found
}

// mimeByExt returns Content-Type for a file extension, without charset.
// This matches PHP's built-in server behavior: let the browser detect encoding.
func mimeByExt(ext string) string {
	m := map[string]string{
		".html":  "text/html",
		".htm":   "text/html",
		".css":   "text/css",
		".js":    "application/javascript",
		".json":  "application/json",
		".xml":   "application/xml",
		".txt":   "text/plain",
		".csv":   "text/csv",
		".svg":   "image/svg+xml",
		".png":   "image/png",
		".jpg":   "image/jpeg",
		".jpeg":  "image/jpeg",
		".gif":   "image/gif",
		".ico":   "image/x-icon",
		".webp":  "image/webp",
		".woff":  "font/woff",
		".woff2": "font/woff2",
		".ttf":   "font/ttf",
		".otf":   "font/otf",
		".eot":   "application/vnd.ms-fontobject",
		".pdf":   "application/pdf",
		".zip":   "application/zip",
		".gz":    "application/gzip",
		".mp4":   "video/mp4",
		".webm":  "video/webm",
		".mp3":   "audio/mpeg",
		".ogg":   "audio/ogg",
		".wav":   "audio/wav",
		".map":   "application/json",
	}
	if ct, ok := m[strings.ToLower(ext)]; ok {
		return ct
	}
	return "application/octet-stream"
}
