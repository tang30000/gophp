package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"io/ioutil"
	"net/http"
	"strings"
	"time"
)

// ============================================================================
// curl extension
// ============================================================================

// CurlHandle holds internal state for a curl session
type CurlHandle struct {
	URL            string
	Method         string
	Headers        []string
	PostData       string
	ReturnTransfer bool
	FollowLocation bool
	Timeout        int
	UserAgent      string
	SSLVerifyPeer  bool
	SSLVerifyHost  int
	HTTPHeader     []string
	ResponseBody   string
	ResponseCode   int64
	Error          string
	IncludeHeader  bool                // CURLOPT_HEADER
	HeaderFunc     object.Object       // CURLOPT_HEADERFUNCTION callback
	WriteFunc      object.Object       // CURLOPT_WRITEFUNCTION callback
	Eval           *Evaluator          // Evaluator ref for callbacks
	Env            *object.Environment // Env ref for callbacks
}

// helper to set a key-value pair in a Hash
func hashSetKV(hash *object.Hash, key string, val object.Object) {
	k := &object.String{Value: key}
	hKey := k.HashKey()
	if _, ok := hash.Data.Pairs[hKey]; !ok {
		hash.Data.Keys = append(hash.Data.Keys, hKey)
	}
	hash.Data.Pairs[hKey] = object.HashPair{Key: k, Value: val}
}

func registerCurlBuiltins(builtins map[string]*object.Builtin) {

	builtins["curl_init"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			ch := &CurlHandle{
				Method:         "GET",
				ReturnTransfer: false,
				FollowLocation: false, // PHP curl default: no auto-follow
				Timeout:        30,
				SSLVerifyPeer:  true,
				SSLVerifyHost:  2,
			}
			if len(params.Args) >= 1 {
				eval := params.Context.(*Evaluator)
				ch.URL = eval.objectToString(params.Args[0], params.Env, params.Writer)
			}
			return &object.Resource{TypeName: "curl", Data: ch}
		},
	}

	builtins["curl_setopt"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return object.FALSE
			}
			res, ok := params.Args[0].(*object.Resource)
			if !ok || res.Data == nil {
				return object.FALSE
			}
			ch, ok := res.Data.(*CurlHandle)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			ch.Eval = eval
			ch.Env = params.Env
			opt := toInt64(params.Args[1])
			switch opt {
			case 10002: // CURLOPT_URL
				ch.URL = eval.objectToString(params.Args[2], params.Env, params.Writer)
			case 47: // CURLOPT_POST
				if isTruthy(params.Args[2]) {
					ch.Method = "POST"
				}
			case 10015: // CURLOPT_POSTFIELDS
				ch.PostData = eval.objectToString(params.Args[2], params.Env, params.Writer)
				if ch.Method == "GET" {
					ch.Method = "POST"
				}
			case 10036: // CURLOPT_CUSTOMREQUEST
				ch.Method = eval.objectToString(params.Args[2], params.Env, params.Writer)
			case 19913: // CURLOPT_RETURNTRANSFER
				ch.ReturnTransfer = isTruthy(params.Args[2])
			case 52: // CURLOPT_FOLLOWLOCATION
				ch.FollowLocation = isTruthy(params.Args[2])
			case 13: // CURLOPT_TIMEOUT
				ch.Timeout = int(toInt64(params.Args[2]))
			case 10018: // CURLOPT_USERAGENT
				ch.UserAgent = eval.objectToString(params.Args[2], params.Env, params.Writer)
			case 64: // CURLOPT_SSL_VERIFYPEER
				ch.SSLVerifyPeer = isTruthy(params.Args[2])
			case 81: // CURLOPT_SSL_VERIFYHOST
				ch.SSLVerifyHost = int(toInt64(params.Args[2]))
			case 10023: // CURLOPT_HTTPHEADER
				if arr, ok := params.Args[2].(*object.Array); ok {
					ch.HTTPHeader = nil
					for _, el := range arr.Data.Elements {
						ch.HTTPHeader = append(ch.HTTPHeader, eval.objectToString(el, params.Env, params.Writer))
					}
				}
			case 155: // CURLOPT_TIMEOUT_MS
				ms := int(toInt64(params.Args[2]))
				ch.Timeout = (ms + 999) / 1000 // ceil to seconds
			case 156: // CURLOPT_CONNECTTIMEOUT_MS
				// accept, stored as timeout
			case 78: // CURLOPT_CONNECTTIMEOUT
				// accept
			case 42: // CURLOPT_HEADER
				ch.IncludeHeader = isTruthy(params.Args[2])
			case 44: // CURLOPT_NOBODY
				if isTruthy(params.Args[2]) {
					ch.Method = "HEAD"
				}
			case 80: // CURLOPT_HTTPGET
				if isTruthy(params.Args[2]) {
					ch.Method = "GET"
				}
			case 10102: // CURLOPT_ENCODING
				// accept (Go handles encoding automatically)
			case 68: // CURLOPT_MAXREDIRS
				// accept
			case 10016: // CURLOPT_REFERER
				// accept
			case 84: // CURLOPT_HTTP_VERSION
				// accept
			case 98: // CURLOPT_BUFFERSIZE
				// accept
			case 10065: // CURLOPT_CAINFO
				// accept (Go uses system certs)
			case 10097: // CURLOPT_CAPATH
				// accept
			case 119: // CURLOPT_SAFE_UPLOAD
				// accept
			case 181: // CURLOPT_PROTOCOLS
				// accept
			case 182: // CURLOPT_REDIR_PROTOCOLS
				// accept
			case 20079: // CURLOPT_HEADERFUNCTION
				if params.Args[2] == object.NULL {
					ch.HeaderFunc = nil
				} else {
					ch.HeaderFunc = params.Args[2]
				}
			case 20011: // CURLOPT_WRITEFUNCTION
				if params.Args[2] == object.NULL {
					ch.WriteFunc = nil
				} else {
					ch.WriteFunc = params.Args[2]
				}
			case 41: // CURLOPT_VERBOSE
				// accept
			case 32: // CURLOPT_SSLVERSION
				// accept
			default:
				// Unknown option, silently accept
			}
			return object.TRUE
		},
	}

	builtins["curl_setopt_array"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			res, ok := params.Args[0].(*object.Resource)
			if !ok {
				return object.FALSE
			}
			if h, ok := params.Args[1].(*object.Hash); ok {
				for _, k := range h.Data.Keys {
					pair := h.Data.Pairs[k]
					setArgs := []object.Object{res, pair.Key, pair.Value}
					builtins["curl_setopt"].Fn(object.BuiltinParams{
						Args:    setArgs,
						Env:     params.Env,
						Writer:  params.Writer,
						Context: params.Context,
					})
				}
			}
			return object.TRUE
		},
	}

	builtins["curl_exec"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			res, ok := params.Args[0].(*object.Resource)
			if !ok || res.Data == nil {
				return object.FALSE
			}
			ch, ok := res.Data.(*CurlHandle)
			if !ok {
				return object.FALSE
			}

			client := &http.Client{
				Timeout: time.Duration(ch.Timeout) * time.Second,
			}
			if !ch.FollowLocation {
				client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
					return http.ErrUseLastResponse
				}
			}

			var body *strings.Reader
			if ch.PostData != "" {
				body = strings.NewReader(ch.PostData)
			}

			var req *http.Request
			var err error
			if body != nil {
				req, err = http.NewRequest(ch.Method, ch.URL, body)
			} else {
				req, err = http.NewRequest(ch.Method, ch.URL, nil)
			}
			if err != nil {
				ch.Error = err.Error()
				return object.FALSE
			}

			if ch.UserAgent != "" {
				req.Header.Set("User-Agent", ch.UserAgent)
			}
			for _, h := range ch.HTTPHeader {
				parts := strings.SplitN(h, ":", 2)
				if len(parts) == 2 {
					req.Header.Set(strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]))
				}
			}
			if ch.Method == "POST" && ch.PostData != "" && req.Header.Get("Content-Type") == "" {
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}

			resp, err := client.Do(req)
			if err != nil {
				ch.Error = err.Error()
				return object.FALSE
			}
			defer resp.Body.Close()

			ch.ResponseCode = int64(resp.StatusCode)
			respBody, err := ioutil.ReadAll(resp.Body)
			if err != nil {
				ch.Error = err.Error()
				return object.FALSE
			}

			ch.ResponseBody = string(respBody)

			// If CURLOPT_HEADERFUNCTION is set, call it for each header line
			if ch.HeaderFunc != nil && ch.Eval != nil {
				resObj := params.Args[0]
				// Always use HTTP/1.1 format for the status line.
				// PHP's Requests library parser only matches HTTP/1.x and Go's
				// http.Client may negotiate HTTP/2, so we normalize here.
				statusLine := fmt.Sprintf("HTTP/1.1 %d %s\r\n",
					resp.StatusCode, http.StatusText(resp.StatusCode))
				ch.Eval.applyFunction(nil, ch.HeaderFunc, []object.Object{
					resObj, &object.String{Value: statusLine},
				}, ch.Env, params.Writer)

				// Send each header
				for key, vals := range resp.Header {
					for _, val := range vals {
						hdrLine := fmt.Sprintf("%s: %s\r\n", key, val)
						ch.Eval.applyFunction(nil, ch.HeaderFunc, []object.Object{
							resObj, &object.String{Value: hdrLine},
						}, ch.Env, params.Writer)
					}
				}

				// Send blank line to indicate end of headers
				ch.Eval.applyFunction(nil, ch.HeaderFunc, []object.Object{
					resObj, &object.String{Value: "\r\n"},
				}, ch.Env, params.Writer)
			}

			// If CURLOPT_WRITEFUNCTION is set, call it with the body
			if ch.WriteFunc != nil && ch.Eval != nil {
				resObj := params.Args[0]
				ch.Eval.applyFunction(nil, ch.WriteFunc, []object.Object{
					resObj, &object.String{Value: ch.ResponseBody},
				}, ch.Env, params.Writer)
			}

			if ch.ReturnTransfer {
				return &object.String{Value: ch.ResponseBody}
			}
			return object.TRUE
		},
	}

	builtins["curl_getinfo"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			res, ok := params.Args[0].(*object.Resource)
			if !ok || res.Data == nil {
				return object.FALSE
			}
			ch, ok := res.Data.(*CurlHandle)
			if !ok {
				return object.FALSE
			}

			// If specific option requested
			if len(params.Args) >= 2 {
				opt := toInt64(params.Args[1])
				switch opt {
				case 0x200002: // CURLINFO_RESPONSE_CODE / CURLINFO_HTTP_CODE
					return &object.Integer{Value: ch.ResponseCode}
				case 0x100001: // CURLINFO_EFFECTIVE_URL
					return &object.String{Value: ch.URL}
				default:
					return &object.String{Value: ""}
				}
			}

			// Return full info hash
			info := object.NewHash()
			hashSetKV(info, "url", &object.String{Value: ch.URL})
			hashSetKV(info, "http_code", &object.Integer{Value: ch.ResponseCode})
			hashSetKV(info, "content_type", &object.String{Value: ""})
			return info
		},
	}

	builtins["curl_error"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			res, ok := params.Args[0].(*object.Resource)
			if !ok || res.Data == nil {
				return &object.String{Value: ""}
			}
			ch, ok := res.Data.(*CurlHandle)
			if !ok {
				return &object.String{Value: ""}
			}
			return &object.String{Value: ch.Error}
		},
	}

	builtins["curl_errno"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			res, ok := params.Args[0].(*object.Resource)
			if !ok || res.Data == nil {
				return &object.Integer{Value: 0}
			}
			ch, ok := res.Data.(*CurlHandle)
			if !ok {
				return &object.Integer{Value: 0}
			}
			if ch.Error != "" {
				return &object.Integer{Value: 7} // CURLE_COULDNT_CONNECT
			}
			return &object.Integer{Value: 0}
		},
	}

	builtins["curl_close"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NULL
		},
	}

	builtins["curl_version"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			info := object.NewHash()
			hashSetKV(info, "version_number", &object.Integer{Value: 0x074800})
			hashSetKV(info, "version", &object.String{Value: "7.72.0"})
			hashSetKV(info, "ssl_version", &object.String{Value: "OpenSSL/1.1.1k"})
			hashSetKV(info, "libz_version", &object.String{Value: "1.2.11"})
			hashSetKV(info, "host", &object.String{Value: "x86_64-pc-linux-gnu"})
			// features bitmask: CURL_VERSION_SSL(4) | CURL_VERSION_LIBZ(8) | CURL_VERSION_IPV6(1) | etc.
			hashSetKV(info, "features", &object.Integer{Value: 4 | 8 | 1 | 32 | 64 | 256})
			// protocols
			protocols := object.NewArray(nil)
			protocols.Data.Elements = append(protocols.Data.Elements,
				&object.String{Value: "http"},
				&object.String{Value: "https"},
				&object.String{Value: "ftp"},
				&object.String{Value: "ftps"},
			)
			hashSetKV(info, "protocols", protocols)
			return info
		},
	}
}

// ============================================================================
// fileinfo extension
// ============================================================================

func registerFileinfoBuiltins(builtins map[string]*object.Builtin) {
	builtins["finfo_open"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Resource{TypeName: "finfo", Data: "finfo"}
		},
	}

	builtins["finfo_file"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			filename := eval.objectToString(params.Args[1], params.Env, params.Writer)
			mime := detectMimeType(filename)
			return &object.String{Value: mime}
		},
	}

	builtins["finfo_buffer"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Minimal stub: returns a generic MIME type
			// In real PHP, this inspects the buffer content to detect MIME
			return &object.String{Value: "application/octet-stream"}
		},
	}

	builtins["finfo_close"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE
		},
	}

	builtins["mime_content_type"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			filename := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return &object.String{Value: detectMimeType(filename)}
		},
	}
}

// detectMimeType returns a MIME type based on file extension
func detectMimeType(filename string) string {
	lower := strings.ToLower(filename)
	switch {
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(lower, ".png"):
		return "image/png"
	case strings.HasSuffix(lower, ".gif"):
		return "image/gif"
	case strings.HasSuffix(lower, ".webp"):
		return "image/webp"
	case strings.HasSuffix(lower, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(lower, ".ico"):
		return "image/x-icon"
	case strings.HasSuffix(lower, ".bmp"):
		return "image/bmp"
	case strings.HasSuffix(lower, ".css"):
		return "text/css"
	case strings.HasSuffix(lower, ".js"):
		return "application/javascript"
	case strings.HasSuffix(lower, ".json"):
		return "application/json"
	case strings.HasSuffix(lower, ".xml"):
		return "application/xml"
	case strings.HasSuffix(lower, ".html"), strings.HasSuffix(lower, ".htm"):
		return "text/html"
	case strings.HasSuffix(lower, ".txt"):
		return "text/plain"
	case strings.HasSuffix(lower, ".pdf"):
		return "application/pdf"
	case strings.HasSuffix(lower, ".zip"):
		return "application/zip"
	case strings.HasSuffix(lower, ".gz"):
		return "application/gzip"
	case strings.HasSuffix(lower, ".mp3"):
		return "audio/mpeg"
	case strings.HasSuffix(lower, ".mp4"):
		return "video/mp4"
	case strings.HasSuffix(lower, ".php"):
		return "text/x-php"
	case strings.HasSuffix(lower, ".woff"):
		return "font/woff"
	case strings.HasSuffix(lower, ".woff2"):
		return "font/woff2"
	case strings.HasSuffix(lower, ".ttf"):
		return "font/ttf"
	case strings.HasSuffix(lower, ".eot"):
		return "application/vnd.ms-fontobject"
	default:
		return "application/octet-stream"
	}
}

// ============================================================================
// GD extension - enhanced gd_info with proper data
// ============================================================================

func registerGDBuiltins(builtins map[string]*object.Builtin) {
	// Override the stub gd_info with a proper implementation
	builtins["gd_info"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			info := object.NewHash()
			hashSetKV(info, "GD Version", &object.String{Value: "bundled (2.1.0 compatible)"})
			hashSetKV(info, "FreeType Support", object.TRUE)
			hashSetKV(info, "FreeType Linkage", &object.String{Value: "with freetype"})
			hashSetKV(info, "GIF Read Support", object.TRUE)
			hashSetKV(info, "GIF Create Support", object.TRUE)
			hashSetKV(info, "JPEG Support", object.TRUE)
			hashSetKV(info, "PNG Support", object.TRUE)
			hashSetKV(info, "WBMP Support", object.TRUE)
			hashSetKV(info, "XPM Support", object.FALSE)
			hashSetKV(info, "XBM Support", object.TRUE)
			hashSetKV(info, "WebP Support", object.TRUE)
			hashSetKV(info, "BMP Support", object.TRUE)
			hashSetKV(info, "JIS-mapped Japanese Font Support", object.FALSE)
			return info
		},
	}

	// imagetypes - bitmask of supported types
	builtins["imagetypes"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: 1 | 2 | 4 | 8 | 32 | 64} // GIF+JPG+PNG+WBMP+WEBP+BMP
		},
	}
}

// DOMNode, DOMDocument, DOMElement classes are now registered in class_dom.go
// via RegisterDOMClassesImpl()
