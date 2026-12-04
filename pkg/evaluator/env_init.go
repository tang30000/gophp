package evaluator

import (
	"bytes"
	"github.com/tang30000/gophp/pkg/config"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// (cleaned comment)
func (e *Evaluator) SetupSuperglobals(env *object.Environment, phpSelf string) {
	// 1. $_SERVER
	serverHash := object.NewHash()
	hostname, _ := os.Hostname()
	// DOCUMENT_ROOT is empty in CLI if RootDir is not explicitly set to emulate high-privilege
	docRoot := ""
	scriptFilename := phpSelf
	if e.RootDir != "" {
		absDocRoot, _ := filepath.Abs(e.RootDir)
		docRoot = absDocRoot
		scriptFilename = filepath.Join(absDocRoot, phpSelf)
	}

	// Default to OS hostname for CLI mode; InjectWebFields will override with the actual HTTP Host
	e.setHashString(serverHash, "HTTP_HOST", hostname)
	e.setHashString(serverHash, "SERVER_NAME", hostname)
	e.setHashString(serverHash, "SERVER_SOFTWARE", config.GetServerSoftware())
	e.setHashInt(serverHash, "REQUEST_TIME", time.Now().Unix())
	e.setHashString(serverHash, "PHP_SELF", phpSelf)
	e.setHashString(serverHash, "SCRIPT_NAME", phpSelf)
	e.setHashString(serverHash, "DOCUMENT_ROOT", docRoot)
	e.setHashString(serverHash, "SCRIPT_FILENAME", scriptFilename)

	// Only inject OS environment variables and argv/argc in CLI mode
	// In web mode, PHP's $_SERVER only contains HTTP/server vars, not OS env
	if e.Request == nil {
		for _, pair := range os.Environ() {
			idx := strings.Index(pair, "=")
			if idx == -1 {
				continue
			}
			e.setHashString(serverHash, pair[:idx], pair[idx+1:])
		}

		argvValues := os.Args
		argv := object.NewArray(make([]object.Object, len(argvValues)))
		for i, v := range argvValues {
			argv.Data.Elements[i] = &object.String{Value: v}
		}
		e.setHash(serverHash, "argv", argv)
		e.setHashInt(serverHash, "argc", int64(len(argvValues)))
	}
	env.Set("$_SERVER", serverHash)

	// (cleaned comment)
	envHash := object.NewHash()
	for _, pair := range os.Environ() {
		idx := strings.Index(pair, "=")
		if idx == -1 {
			continue
		}
		e.setHashString(envHash, pair[:idx], pair[idx+1:])
	}
	env.Set("$_ENV", envHash)

	// (cleaned comment)
	getHash := object.NewHash()
	postHash := object.NewHash()
	filesHash := object.NewHash()
	cookieHash := object.NewHash()
	sessionHash := object.NewHash()

	env.Set("$_GET", getHash)
	env.Set("$_POST", postHash)
	env.Set("$_FILES", filesHash)
	env.Set("$_COOKIE", cookieHash)
	env.Set("$_SESSION", sessionHash)

	// Inject $GLOBALS as a direct reference to the environment
	env.Set("$GLOBALS", &object.GlobalArray{Env: env})

	// (cleaned comment)
	if e.Request != nil {
		e.InjectWebFields(env, e.Request)
	}

	// (cleaned comment)
	e.setupRequest(env)
}

// (cleaned comment)
func (e *Evaluator) InjectWebFields(env *object.Environment, r *http.Request) {
	serverObj, _ := env.Get("$_SERVER")
	serverHash := serverObj.(*object.Hash)

	e.setHashString(serverHash, "REQUEST_METHOD", r.Method)
	e.setHashString(serverHash, "REQUEST_URI", r.URL.RequestURI())
	e.setHashString(serverHash, "QUERY_STRING", r.URL.RawQuery)
	// Go's RemoteAddr includes port (e.g., "127.0.0.1:12345"); PHP REMOTE_ADDR is IP only
	remoteAddr := r.RemoteAddr
	if colonIdx := strings.LastIndex(remoteAddr, ":"); colonIdx != -1 {
		// Handle both IPv4 ("1.2.3.4:5678") and IPv6 ("[::1]:5678")
		host := remoteAddr[:colonIdx]
		if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
			host = host[1 : len(host)-1]
		}
		remoteAddr = host
	}
	e.setHashString(serverHash, "REMOTE_ADDR", remoteAddr)

	// Go's net/http stores Host header in r.Host, not in r.Header
	if r.Host != "" {
		e.setHashString(serverHash, "HTTP_HOST", r.Host)
		// SERVER_NAME is the hostname portion without port
		serverName := r.Host
		serverPort := "80"
		if colonIdx := strings.LastIndex(r.Host, ":"); colonIdx != -1 {
			serverName = r.Host[:colonIdx]
			serverPort = r.Host[colonIdx+1:]
		}
		e.setHashString(serverHash, "SERVER_NAME", serverName)
		e.setHashString(serverHash, "SERVER_PORT", serverPort)
	}

	// (cleaned comment)
	for name, values := range r.Header {
		if len(values) > 0 {
			key := strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
			if key != "CONTENT_TYPE" && key != "CONTENT_LENGTH" {
				key = "HTTP_" + key
			}
			e.setHashString(serverHash, key, values[0])
		}
	}

	// Read raw request body for php://input support.
	// Must be done BEFORE ParseForm/ParseMultipartForm which consume the body.
	if r.Body != nil {
		bodyBytes, err := io.ReadAll(r.Body)
		if err == nil {
			e.RawRequestBody = bodyBytes
			// Replace the body so ParseForm can still read it
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		}
	}

	// (cleaned comment)
	getObj, _ := env.Get("$_GET")
	getHash := getObj.(*object.Hash)
	for key, values := range r.URL.Query() {
		if len(values) > 0 {
			e.setNestedValue(getHash, key, values[0])
		}
	}

	// (cleaned comment)
	if r.Method == "POST" {
		contentType := r.Header.Get("Content-Type")
		if strings.HasPrefix(contentType, "multipart/form-data") {
			// multipart/form-data: used by forms with file uploads or enctype="multipart/form-data"
			r.ParseMultipartForm(32 << 20) // 32 MB max memory
		} else {
			r.ParseForm()
		}
		postObj, _ := env.Get("$_POST")
		postHash := postObj.(*object.Hash)
		for key, values := range r.PostForm {
			if len(values) > 0 {
				e.setNestedValue(postHash, key, values[0])
			}
		}

		// (cleaned comment)
		if r.MultipartForm != nil && r.MultipartForm.File != nil {
			filesObj, _ := env.Get("$_FILES")
			filesHash := filesObj.(*object.Hash)
			for fieldName, fileHeaders := range r.MultipartForm.File {
				if len(fileHeaders) > 0 {
					fh := fileHeaders[0]
					fileEntry := object.NewHash()
					e.setHashString(fileEntry, "name", fh.Filename)
					e.setHashString(fileEntry, "type", fh.Header.Get("Content-Type"))
					e.setHashInt(fileEntry, "size", fh.Size)

					// (cleaned comment)
					uploadErr := int64(0)
					tmpName := ""
					src, err := fh.Open()
					if err != nil {
						uploadErr = 6 // UPLOAD_ERR_NO_TMP_DIR
					} else {
						// (cleaned comment)
						tmpDir := e.getRequestTempDir()
						ext := filepath.Ext(fh.Filename)
						tmpFile, err := os.CreateTemp(tmpDir, "php_upload_*"+ext)
						if err != nil {
							src.Close()
							uploadErr = 6 // UPLOAD_ERR_NO_TMP_DIR
						} else {
							_, err = io.Copy(tmpFile, src)
							src.Close()
							tmpFile.Close()
							if err != nil {
								os.Remove(tmpFile.Name())
								uploadErr = 3 // UPLOAD_ERR_PARTIAL
							} else {
								tmpName = tmpFile.Name()
								// (cleaned comment)
								e.tempFiles = append(e.tempFiles, tmpName)
							}
						}
					}

					e.setHashInt(fileEntry, "error", uploadErr)
					e.setHashString(fileEntry, "tmp_name", tmpName)
					e.setHash(filesHash, fieldName, fileEntry)
				}
			}
		}
	}

	// (cleaned comment)
	cookieObj, _ := env.Get("$_COOKIE")
	cookieHash := cookieObj.(*object.Hash)
	for _, c := range r.Cookies() {
		// PHP auto-decodes cookie values using percent-decoding (NOT form-encoding).
		// Use PathUnescape instead of QueryUnescape because QueryUnescape converts
		// '+' to space (form encoding), which corrupts base64 cookie values like
		// Laravel's encrypted session cookies that may contain '+'.
		decoded, err := url.PathUnescape(c.Value)
		if err != nil {
			decoded = c.Value // fallback to raw if decode fails
		}
		decodedName, err := url.PathUnescape(c.Name)
		if err != nil {
			decodedName = c.Name
		}
		e.setHashString(cookieHash, decodedName, decoded)
	}
}

func (e *Evaluator) setupRequest(env *object.Environment) {
	requestHash := object.NewHash()
	order := e.GetConfig("variables_order")
	if order == "" {
		order = "EGPCS" // Default
	}

	for _, char := range order {
		switch char {
		case 'E', 'e':
			if obj, ok := env.Get("$_ENV"); ok {
				e.mergeHash(requestHash, obj.(*object.Hash))
			}
		case 'G', 'g':
			if obj, ok := env.Get("$_GET"); ok {
				e.mergeHash(requestHash, obj.(*object.Hash))
			}
		case 'P', 'p':
			if obj, ok := env.Get("$_POST"); ok {
				e.mergeHash(requestHash, obj.(*object.Hash))
			}
		case 'C', 'c':
			if obj, ok := env.Get("$_COOKIE"); ok {
				e.mergeHash(requestHash, obj.(*object.Hash))
			}
		case 'S', 's':
			// $_SERVER is usually not included in standard $_REQUEST unless configured
		}
	}
	env.Set("$_REQUEST", requestHash)
}

func (e *Evaluator) mergeHash(dest *object.Hash, src *object.Hash) {
	for _, k := range src.Data.Keys {
		if _, exists := dest.Data.Pairs[k]; !exists {
			dest.Data.Keys = append(dest.Data.Keys, k)
		}
		dest.Data.Pairs[k] = src.Data.Pairs[k]
	}
}

func (e *Evaluator) setHashString(hash *object.Hash, key, val string) {
	k := &object.String{Value: key}
	v := &object.String{Value: val}
	hKey := k.HashKey()
	if _, ok := hash.Data.Pairs[hKey]; !ok {
		hash.Data.Keys = append(hash.Data.Keys, hKey)
	}
	hash.Data.Pairs[hKey] = object.HashPair{Key: k, Value: v}
}

func (e *Evaluator) setHashInt(hash *object.Hash, key string, val int64) {
	k := &object.String{Value: key}
	v := &object.Integer{Value: val}
	hKey := k.HashKey()
	if _, ok := hash.Data.Pairs[hKey]; !ok {
		hash.Data.Keys = append(hash.Data.Keys, hKey)
	}
	hash.Data.Pairs[hKey] = object.HashPair{Key: k, Value: v}
}

func (e *Evaluator) setHash(hash *object.Hash, key string, val object.Object) {
	k := &object.String{Value: key}
	hKey := k.HashKey()
	if _, ok := hash.Data.Pairs[hKey]; !ok {
		hash.Data.Keys = append(hash.Data.Keys, hKey)
	}
	hash.Data.Pairs[hKey] = object.HashPair{Key: k, Value: val}
}

// (cleaned comment)
// (cleaned comment)
func phpParseKey(key string) []string {
	bracketIdx := strings.Index(key, "[")
	if bracketIdx == -1 {
		return []string{key}
	}

	parts := []string{key[:bracketIdx]}
	rest := key[bracketIdx:]

	for len(rest) > 0 {
		if rest[0] != '[' {
			break
		}
		closeIdx := strings.Index(rest, "]")
		if closeIdx == -1 {
			break
		}
		parts = append(parts, rest[1:closeIdx])
		rest = rest[closeIdx+1:]
	}
	return parts
}

// setNestedValue sets a value in a Hash using PHP bracket notation
// (cleaned comment)
func (e *Evaluator) setNestedValue(hash *object.Hash, key string, value string) {
	parts := phpParseKey(key)
	if len(parts) == 1 {
		// Simple key, no brackets
		e.setHashString(hash, key, value)
		return
	}

	// Navigate/create nested Hashes
	current := hash
	for i := 0; i < len(parts)-1; i++ {
		part := parts[i]
		k := &object.String{Value: part}
		hKey := k.HashKey()

		if existing, ok := current.Data.Pairs[hKey]; ok {
			// Key exists, try to use existing Hash
			if h, ok := existing.Value.(*object.Hash); ok {
				current = h
			} else {
				// Overwrite non-hash value with a new hash
				newHash := object.NewHash()
				current.Data.Pairs[hKey] = object.HashPair{Key: k, Value: newHash}
				current = newHash
			}
		} else {
			// Create new nested Hash
			newHash := object.NewHash()
			current.Data.Keys = append(current.Data.Keys, hKey)
			current.Data.Pairs[hKey] = object.HashPair{Key: k, Value: newHash}
			current = newHash
		}
	}

	// Set the final value
	lastKey := parts[len(parts)-1]
	if lastKey == "" {
		// (cleaned comment)
		idx := int64(len(current.Data.Pairs))
		k := &object.Integer{Value: idx}
		hKey := k.HashKey()
		current.Data.Keys = append(current.Data.Keys, hKey)
		current.Data.Pairs[hKey] = object.HashPair{Key: k, Value: &object.String{Value: value}}
	} else {
		e.setHashString(current, lastKey, value)
	}
}
