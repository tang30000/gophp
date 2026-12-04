package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/session"
	"time"
)

func registerSessionBuiltins(builtins map[string]*object.Builtin) {
	builtins["session_start"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)

			if eval.SessionActive {
				return object.TRUE // Already started
			}

			sessionName := eval.SessionName

			// 1. Check for existing session cookie in $_COOKIE
			env := params.Env
			var existingID string
			if cookieObj, ok := env.Get("$_COOKIE"); ok {
				if cookieHash, ok := cookieObj.(*object.Hash); ok {
					key := &object.String{Value: sessionName}
					hk := key.HashKey()
					if pair, ok := cookieHash.Data.Pairs[hk]; ok {
						if strVal, ok := pair.Value.(*object.String); ok {
							existingID = strVal.Value
						}
					}
				}
			}

			// Also check the HTTP request cookie directly
			if existingID == "" && eval.Request != nil {
				if cookie, err := eval.Request.Cookie(sessionName); err == nil {
					existingID = cookie.Value
				}
			}

			if existingID != "" {
				// 2a. Existing session: load from manager
				eval.SessionID = existingID
				if eval.SessionManager != nil {
					sess, found := eval.SessionManager.Get(existingID)
					if !found {
						sess, _ = eval.SessionManager.LoadFromDisk(existingID)
						if sess != nil {
							eval.SessionManager.Set(sess)
						}
					}
					if sess != nil {
						loadSessionData(eval, env, sess)
					}
				}
			} else {
				// 2b. New session: generate ID and set cookie
				eval.SessionID = generateSessionID()
				cookieStr := eval.buildSessionCookie()
				eval.ResponseHeaders["Set-Cookie"] = append(eval.ResponseHeaders["Set-Cookie"], cookieStr)
			}

			eval.SessionActive = true

			// PHP defines the SID constant after session_start().
			// If session ID came from a cookie, SID is "" (empty).
			// If no cookie (new session), SID is "session_name=session_id".
			if existingID != "" {
				// (cleaned comment)
				params.Env.DefineConstant("SID", &object.String{Value: ""})
			} else {
				// (cleaned comment)
				params.Env.DefineConstant("SID", &object.String{Value: eval.SessionName + "=" + eval.SessionID})
			}

			return object.TRUE
		},
	}

	builtins["session_destroy"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if !eval.SessionActive {
				return object.FALSE
			}

			// Remove from manager
			if eval.SessionManager != nil && eval.SessionID != "" {
				eval.SessionManager.Remove(eval.SessionID)
			}

			// Clear $_SESSION
			if sessObj, ok := params.Env.Get("$_SESSION"); ok {
				if hash, ok := sessObj.(*object.Hash); ok {
					hash.Data.Pairs = make(map[object.HashKey]object.HashPair)
					hash.Data.Keys = nil
				}
			}

			eval.SessionActive = false
			eval.SessionID = ""
			return object.TRUE
		},
	}

	builtins["session_id"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)

			// (cleaned comment)
			if len(params.Args) > 0 {
				if newID, ok := params.Args[0].(*object.String); ok {
					oldID := eval.SessionID
					eval.SessionID = newID.Value
					return &object.String{Value: oldID}
				}
			}

			return &object.String{Value: eval.SessionID}
		},
	}

	builtins["session_name"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			oldName := eval.SessionName

			if len(params.Args) > 0 {
				if newName, ok := params.Args[0].(*object.String); ok {
					eval.SessionName = newName.Value
				}
			}

			return &object.String{Value: oldName}
		},
	}

	builtins["session_status"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if eval.SessionActive {
				return &object.Integer{Value: 2} // PHP_SESSION_ACTIVE
			}
			return &object.Integer{Value: 1} // PHP_SESSION_NONE
		},
	}

	builtins["session_write_close"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if !eval.SessionActive {
				return object.FALSE
			}
			syncSessionToManager(eval, params.Env)
			eval.SessionActive = false
			return object.TRUE
		},
	}

	// session_commit is an alias for session_write_close
	builtins["session_commit"] = builtins["session_write_close"]

	builtins["session_regenerate_id"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if !eval.SessionActive {
				return object.FALSE
			}

			deleteOld := false
			if len(params.Args) > 0 {
				if b, ok := params.Args[0].(*object.Boolean); ok {
					deleteOld = b.Value
				}
			}

			oldID := eval.SessionID
			eval.SessionID = generateSessionID()

			// Update session cookie via Set-Cookie header
			cookieStr := eval.buildSessionCookie()
			eval.ResponseHeaders["Set-Cookie"] = append(eval.ResponseHeaders["Set-Cookie"], cookieStr)

			if deleteOld && eval.SessionManager != nil {
				eval.SessionManager.Remove(oldID)
			}

			return object.TRUE
		},
	}

	// Stub functions that don't need real implementation for basic session support
	builtins["session_abort"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["session_cache_expire"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.Integer{Value: 180} },
	}
	builtins["session_cache_limiter"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: "nocache"} },
	}
	builtins["session_create_id"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.String{Value: generateSessionID()}
		},
	}
	builtins["session_decode"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["session_encode"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: ""} },
	}
	builtins["session_gc"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.Integer{Value: 0} },
	}
	builtins["session_get_cookie_params"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			res := object.NewHash()
			eval.setHashValue(res, "lifetime", &object.Integer{Value: eval.SessionCookieLifetime})
			eval.setHashValue(res, "path", &object.String{Value: eval.SessionCookiePath})
			eval.setHashValue(res, "domain", &object.String{Value: eval.SessionCookieDomain})
			eval.setHashValue(res, "secure", phpBool(eval.SessionCookieSecure))
			eval.setHashValue(res, "httponly", phpBool(eval.SessionCookieHttpOnly))
			eval.setHashValue(res, "samesite", &object.String{Value: eval.SessionCookieSameSite})
			return res
		},
	}
	builtins["session_module_name"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: "files"} },
	}
	builtins["session_register_shutdown"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.NULL },
	}
	builtins["session_reset"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["session_save_path"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: "/tmp"} },
	}
	builtins["session_set_cookie_params"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if len(params.Args) == 0 {
				return object.TRUE
			}
			// PHP 7.3+ supports an options array as first arg
			if h, ok := params.Args[0].(*object.Hash); ok {
				if v := hashGetString(h, "lifetime"); v != nil {
					eval.SessionCookieLifetime = toInt64(v)
				}
				if v := hashGetString(h, "path"); v != nil {
					eval.SessionCookiePath = v.(*object.String).Value
				}
				if v := hashGetString(h, "domain"); v != nil {
					eval.SessionCookieDomain = v.(*object.String).Value
				}
				if v := hashGetString(h, "secure"); v != nil {
					eval.SessionCookieSecure = isTruthy(v)
				}
				if v := hashGetString(h, "httponly"); v != nil {
					eval.SessionCookieHttpOnly = isTruthy(v)
				}
				if v := hashGetString(h, "samesite"); v != nil {
					if s, ok := v.(*object.String); ok {
						eval.SessionCookieSameSite = s.Value
					}
				}
				return object.TRUE
			}
			// Legacy positional args: lifetime [, path [, domain [, secure [, httponly]]]]
			eval.SessionCookieLifetime = toInt64(params.Args[0])
			if len(params.Args) >= 2 {
				if s, ok := params.Args[1].(*object.String); ok {
					eval.SessionCookiePath = s.Value
				}
			}
			if len(params.Args) >= 3 {
				if s, ok := params.Args[2].(*object.String); ok {
					eval.SessionCookieDomain = s.Value
				}
			}
			if len(params.Args) >= 4 {
				eval.SessionCookieSecure = isTruthy(params.Args[3])
			}
			if len(params.Args) >= 5 {
				eval.SessionCookieHttpOnly = isTruthy(params.Args[4])
			}
			return object.TRUE
		},
	}
	builtins["session_set_save_handler"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["session_unset"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Clear all session variables
			if sessObj, ok := params.Env.Get("$_SESSION"); ok {
				if hash, ok := sessObj.(*object.Hash); ok {
					hash.Data.Pairs = make(map[object.HashKey]object.HashPair)
					hash.Data.Keys = nil
				}
			}
			return object.TRUE
		},
	}
}

// loadSessionData populates $_SESSION from a stored session
func loadSessionData(eval *Evaluator, env *object.Environment, sess *session.Session) {
	if sess.Data == nil {
		return
	}

	sessHash := object.NewHash()
	for k, v := range sess.Data {
		obj := rawToObjectRecursive(v)
		eval.setHashValue(sessHash, k, obj)
	}
	// Always set $_SESSION in the root (global) environment.
	// Builtins receive the calling scope's env, so if session_start()
	// is called from within a function, env might be a local scope.
	// Superglobals must always be stored at the root.
	root := env.GetRoot()
	root.Set("$_SESSION", sessHash)
}

func rawToObjectRecursive(raw interface{}) object.Object {
	switch v := raw.(type) {
	case map[string]interface{}:
		hash := object.NewHash()
		for k, val := range v {
			key := &object.String{Value: k}
			hash.Data.Pairs[key.HashKey()] = object.HashPair{Key: key, Value: rawToObjectRecursive(val)}
			hash.Data.Keys = append(hash.Data.Keys, key.HashKey())
		}
		return hash
	case []interface{}:
		arr := &object.Array{Data: &object.ArrayData{Elements: make([]object.Object, len(v))}}
		for i, val := range v {
			arr.Data.Elements[i] = rawToObjectRecursive(val)
		}
		return arr
	default:
		return rawToObject(v) // Use existing helper for basic types
	}
}

// syncSessionToManager saves the current $_SESSION data to the session manager
func syncSessionToManager(eval *Evaluator, env *object.Environment) {
	if eval.SessionManager == nil || eval.SessionID == "" {
		return
	}

	sessObj, ok := env.Get("$_SESSION")
	if !ok {
		return
	}
	hash, ok := sessObj.(*object.Hash)
	if !ok {
		return
	}

	data := make(map[string]interface{})
	for _, pair := range hash.Data.Pairs {
		k := ObjectToRawKey(pair.Key)
		v := ObjectToRaw(pair.Value)
		data[k] = v
	}

	sess := &session.Session{
		ID:         eval.SessionID,
		Data:       data,
		LastAccess: time.Now(),
	}
	eval.SessionManager.Set(sess)
	eval.SessionManager.SaveAsync(sess)
}

// buildSessionCookie constructs the Set-Cookie header value for the session cookie
// using the current session cookie parameters.
func (e *Evaluator) buildSessionCookie() string {
	s := e.SessionName + "=" + e.SessionID
	if e.SessionCookieLifetime > 0 {
		expires := time.Now().Add(time.Duration(e.SessionCookieLifetime) * time.Second)
		s += "; expires=" + expires.UTC().Format("Mon, 02-Jan-2006 15:04:05 GMT")
		s += "; Max-Age=" + formatInt64(e.SessionCookieLifetime)
	}
	if e.SessionCookiePath != "" {
		s += "; path=" + e.SessionCookiePath
	}
	if e.SessionCookieDomain != "" {
		s += "; domain=" + e.SessionCookieDomain
	}
	if e.SessionCookieSecure {
		s += "; Secure"
	}
	if e.SessionCookieHttpOnly {
		s += "; HttpOnly"
	}
	if e.SessionCookieSameSite != "" {
		s += "; SameSite=" + e.SessionCookieSameSite
	}
	return s
}

func formatInt64(v int64) string {
	return fmt.Sprintf("%d", v)
}

// phpBool converts a Go bool to the PHP Boolean object
func phpBool(v bool) *object.Boolean {
	if v {
		return object.TRUE
	}
	return object.FALSE
}

// hashGetString looks up a value in a Hash by string key
func hashGetString(h *object.Hash, key string) object.Object {
	k := &object.String{Value: key}
	if pair, ok := h.Data.Pairs[k.HashKey()]; ok {
		return pair.Value
	}
	return nil
}
