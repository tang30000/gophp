package evaluator

import (
	"encoding/binary"
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func registerNetworkBuiltins(builtins map[string]*object.Builtin) {
	builtins["header"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 || len(params.Args) > 3 {
				return &object.Error{Message: "header() expects 1-3 parameters"}
			}
			headerStr, ok := params.Args[0].(*object.String)
			if !ok {
				return &object.Error{Message: "header() argument must be string"}
			}

			eval := params.Context.(*Evaluator)

			// Parse $replace parameter (2nd arg, default true)
			replace := true
			if len(params.Args) >= 2 {
				replace = isTruthy(params.Args[1])
			}

			// Handle HTTP status line: header("HTTP/1.1 404 Not Found")
			if strings.HasPrefix(headerStr.Value, "HTTP/") {
				parts := strings.SplitN(headerStr.Value, " ", 3)
				if len(parts) >= 2 {
					if code, err := strconv.Atoi(parts[1]); err == nil {
						eval.ResponseStatusCode = code
					}
				}
				return object.NULL
			}

			// Handle regular headers: header("Content-Type: text/css")
			parts := strings.SplitN(headerStr.Value, ":", 2)
			if len(parts) == 2 {
				key := strings.TrimSpace(parts[0])
				val := strings.TrimSpace(parts[1])

				// PHP behavior: Set-Cookie always appends (never replaces)
				// For other headers: replace=true (default) replaces, replace=false appends
				if strings.EqualFold(key, "Set-Cookie") || !replace {
					eval.ResponseHeaders[key] = append(eval.ResponseHeaders[key], val)
				} else {
					eval.ResponseHeaders[key] = []string{val}
				}

				// PHP behavior: header("Location: ...") automatically sets status 302 if not already 3xx
				if strings.EqualFold(key, "Location") {

					if eval.ResponseStatusCode < 300 || eval.ResponseStatusCode > 399 {
						eval.ResponseStatusCode = 302
					}
				}
			}

			return object.NULL
		},
	}
	builtins["setcookie"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "setcookie() expects at least 1 parameter"}
			}
			name, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}
			value := ""
			if len(params.Args) >= 2 {
				eval := params.Context.(*Evaluator)
				value = eval.objectToString(params.Args[1], params.Env, params.Writer)
			}
			var expires time.Time
			if len(params.Args) >= 3 {
				if ts, ok := params.Args[2].(*object.Integer); ok && ts.Value > 0 {
					expires = time.Unix(ts.Value, 0)
				}
			}
			path := ""
			if len(params.Args) >= 4 {
				if p, ok := params.Args[3].(*object.String); ok {
					path = p.Value
				}
			}
			domain := ""
			if len(params.Args) >= 5 {
				if d, ok := params.Args[4].(*object.String); ok {
					domain = d.Value
				}
			}
			secure := false
			if len(params.Args) >= 6 {
				secure = isTruthy(params.Args[5])
			}
			httponly := false
			if len(params.Args) >= 7 {
				httponly = isTruthy(params.Args[6])
			}

			// Build Set-Cookie header manually to match PHP behavior.
			// PHP's setcookie() URL-encodes name and value automatically.
			// We must NOT use Go's http.SetCookie which would double-encode.
			cookieStr := url.QueryEscape(name.Value) + "=" + url.QueryEscape(value)
			if !expires.IsZero() {
				cookieStr += "; expires=" + expires.UTC().Format("Mon, 02-Jan-2006 15:04:05 GMT")
			}
			if path != "" {
				cookieStr += "; path=" + path
			}
			if domain != "" {
				cookieStr += "; domain=" + domain
			}
			if secure {
				cookieStr += "; Secure"
			}
			if httponly {
				cookieStr += "; HttpOnly"
			}
			// Default SameSite=Lax for modern browser compatibility
			cookieStr += "; SameSite=Lax"

			eval := params.Context.(*Evaluator)
			eval.ResponseHeaders["Set-Cookie"] = append(eval.ResponseHeaders["Set-Cookie"], cookieStr)
			return object.TRUE
		},
	}
	builtins["get_headers"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "get_headers() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			urlStr := eval.objectToString(params.Args[0], params.Env, params.Writer)
			resp, err := http.Get(urlStr)
			if err != nil {
				return object.FALSE
			}
			defer resp.Body.Close()
			assoc := false
			if len(params.Args) >= 2 {
				assoc = isTruthy(params.Args[1])
			}
			if assoc {
				headers := object.NewHash()
				for k, v := range resp.Header {
					if len(v) > 0 {
						setHashString(headers, k, v[0])
					}
				}
				setHashString(headers, "Status", resp.Status)
				return headers
			} else {
				arr := &object.Array{Data: &object.ArrayData{Elements: []object.Object{}}}
				arr.Data.Elements = append(arr.Data.Elements, &object.String{Value: resp.Proto + " " + resp.Status})
				for k, v := range resp.Header {
					for _, val := range v {
						arr.Data.Elements = append(arr.Data.Elements, &object.String{Value: k + ": " + val})
					}
				}
				return arr
			}
		},
	}

	builtins["urlencode"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "urlencode() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			s := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return &object.String{Value: url.QueryEscape(s)}
		},
	}
	builtins["urldecode"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "urldecode() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			s := eval.objectToString(params.Args[0], params.Env, params.Writer)
			res, _ := url.QueryUnescape(s)
			return &object.String{Value: res}
		},
	}
	builtins["http_build_query"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			arg := params.Args[0]
			values := url.Values{}
			switch a := arg.(type) {
			case *object.Array:
				for i, el := range a.Data.Elements {
					eval := params.Context.(*Evaluator)
					values.Add(fmt.Sprintf("%d", i), eval.objectToString(el, params.Env, params.Writer))
				}
			case *object.Hash:
				for _, key := range a.Data.Keys {
					pair := a.Data.Pairs[key]
					eval := params.Context.(*Evaluator)
					values.Add(eval.objectToString(pair.Key, params.Env, params.Writer), eval.objectToString(pair.Value, params.Env, params.Writer))
				}
			}
			return &object.String{Value: values.Encode()}
		},
	}

	builtins["ip2long"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			ipStr := eval.objectToString(params.Args[0], params.Env, params.Writer)
			ip := net.ParseIP(ipStr)
			if ip == nil {
				return object.FALSE
			}
			ipv4 := ip.To4()
			if ipv4 == nil {
				return object.FALSE
			}
			long := int64(binary.BigEndian.Uint32(ipv4))
			return &object.Integer{Value: long}
		},
	}
	builtins["long2ip"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			long := toInt64(params.Args[0])
			if long < 0 || long > 0xFFFFFFFF {
				return object.FALSE
			}
			ip := make(net.IP, 4)
			binary.BigEndian.PutUint32(ip, uint32(long))
			return &object.String{Value: ip.String()}
		},
	}
	builtins["gethostbyname"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			hostname := eval.objectToString(params.Args[0], params.Env, params.Writer)
			ips, err := net.LookupIP(hostname)
			if err != nil || len(ips) == 0 {
				return &object.String{Value: hostname}
			}
			return &object.String{Value: ips[0].String()}
		},
	}
}

// parseSetCookieHeader parses a raw Set-Cookie header value into an http.Cookie.
// Example: "name=value; Path=/; HttpOnly; Secure; SameSite=Lax; expires=..."
func parseSetCookieHeader(headerVal string) http.Cookie {
	cookie := http.Cookie{}
	parts := strings.Split(headerVal, ";")

	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		if i == 0 {
			// First part is name=value
			eqIdx := strings.Index(part, "=")
			if eqIdx >= 0 {
				name, _ := url.QueryUnescape(part[:eqIdx])
				cookie.Name = name
				cookie.Value, _ = url.QueryUnescape(part[eqIdx+1:])
			} else {
				name, _ := url.QueryUnescape(part)
				cookie.Name = name
			}
			continue
		}

		// Attribute parts
		lower := strings.ToLower(part)
		if lower == "httponly" {
			cookie.HttpOnly = true
		} else if lower == "secure" {
			cookie.Secure = true
		} else if eqIdx := strings.Index(part, "="); eqIdx >= 0 {
			attrName := strings.ToLower(strings.TrimSpace(part[:eqIdx]))
			attrVal := strings.TrimSpace(part[eqIdx+1:])
			switch attrName {
			case "path":
				cookie.Path = attrVal
			case "domain":
				cookie.Domain = attrVal
			case "expires":
				// Parse common date formats
				for _, layout := range []string{
					time.RFC1123,
					"Mon, 02-Jan-2006 15:04:05 MST",
					time.RFC1123Z,
					"Mon, 02 Jan 2006 15:04:05 GMT",
				} {
					if t, err := time.Parse(layout, attrVal); err == nil {
						cookie.Expires = t
						break
					}
				}
			case "max-age":
				if v, err := strconv.Atoi(attrVal); err == nil {
					cookie.MaxAge = v
				}
			case "samesite":
				switch strings.ToLower(attrVal) {
				case "lax":
					cookie.SameSite = http.SameSiteLaxMode
				case "strict":
					cookie.SameSite = http.SameSiteStrictMode
				case "none":
					cookie.SameSite = http.SameSiteNoneMode
				}
			}
		}
	}

	return cookie
}
