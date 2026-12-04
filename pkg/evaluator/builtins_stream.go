package evaluator

import (
	"crypto/tls"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

func registerStreamBuiltins(builtins map[string]*object.Builtin) {
	streamStubs := []string{
		"stream_bucket_append", "stream_bucket_make_writeable",
		"stream_bucket_new", "stream_bucket_prepend",
		"stream_context_create", "stream_context_get_default",
		"stream_context_get_options", "stream_context_get_params",
		"stream_context_set_default", "stream_context_set_option",
		"stream_context_set_params", "stream_copy_to_stream",
		"stream_filter_append", "stream_filter_prepend",
		"stream_filter_register", "stream_filter_remove",
		"stream_get_contents", "stream_get_filters",
		"stream_get_line", "stream_get_meta_data",
		"stream_get_transports", "stream_get_wrappers",
		"stream_is_local", "stream_register_wrapper",
		"stream_resolve_include_path", "stream_select",
		"stream_set_blocking", "stream_set_chunk_size",
		"stream_set_read_buffer", "stream_set_timeout",
		"stream_set_write_buffer", "stream_socket_accept",
		"stream_socket_enable_crypto",
		"stream_socket_get_name", "stream_socket_pair",
		"stream_socket_recvfrom", "stream_socket_sendto",
		"stream_socket_server", "stream_socket_shutdown",
		"stream_supports_lock", "stream_wrapper_register",
		"stream_wrapper_restore", "stream_wrapper_unregister",
	}
	for _, name := range streamStubs {
		builtins[name] = &object.Builtin{
			Fn: func(params object.BuiltinParams) object.Object {
				return object.FALSE
			},
		}
	}

	// stream_socket_client($remote_socket, &$errno, &$errstr, $timeout, $flags, $context)
	builtins["stream_socket_client"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			remoteSocket := eval.objectToString(params.Args[0], params.Env, params.Writer)

			// Parse timeout (arg 3, default 30s)
			timeoutSec := 30.0
			if len(params.Args) >= 4 {
				timeoutSec = toFloat64(params.Args[3])
			}
			timeout := time.Duration(timeoutSec * float64(time.Second))

			// Determine protocol and address
			useSSL := false
			addr := remoteSocket
			if strings.HasPrefix(addr, "ssl://") {
				addr = strings.TrimPrefix(addr, "ssl://")
				useSSL = true
			} else if strings.HasPrefix(addr, "tls://") {
				addr = strings.TrimPrefix(addr, "tls://")
				useSSL = true
			} else if strings.HasPrefix(addr, "tcp://") {
				addr = strings.TrimPrefix(addr, "tcp://")
			} else if strings.HasPrefix(addr, "udp://") {
				addr = strings.TrimPrefix(addr, "udp://")
			}

			var conn net.Conn
			var err error

			if useSSL {
				// Extract host for SNI
				host := addr
				if idx := strings.LastIndex(host, ":"); idx >= 0 {
					host = host[:idx]
				}
				dialer := &net.Dialer{Timeout: timeout}
				tlsConfig := &tls.Config{
					ServerName:         host,
					InsecureSkipVerify: true,
				}
				conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
			} else {
				conn, err = net.DialTimeout("tcp", addr, timeout)
			}

			if err != nil {
				// Set errno (arg 1) and errstr (arg 2) by reference if possible
				if len(params.Args) >= 2 {
					if ref, ok := params.Args[1].(*object.Reference); ok {
						ref.Value.Value = &object.Integer{Value: 110}
					}
				}
				if len(params.Args) >= 3 {
					if ref, ok := params.Args[2].(*object.Reference); ok {
						ref.Value.Value = &object.String{Value: err.Error()}
					}
				}
				return object.FALSE
			}

			// Set errno=0 and errstr="" on success
			if len(params.Args) >= 2 {
				if ref, ok := params.Args[1].(*object.Reference); ok {
					ref.Value.Value = &object.Integer{Value: 0}
				}
			}
			if len(params.Args) >= 3 {
				if ref, ok := params.Args[2].(*object.Reference); ok {
					ref.Value.Value = &object.String{Value: ""}
				}
			}

			sr := &object.SocketResource{
				Conn:    conn,
				Timeout: timeout,
			}
			return sr
		},
	}
	builtins["stream_context_create"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Return a Resource representing a stream context
			resource := &object.Resource{
				Id:       0,
				TypeName: "stream-context",
				Data:     make(map[string]interface{}),
			}
			return resource
		},
	}
	builtins["stream_context_set_option"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Accept and silently ignore context options
			return object.TRUE
		},
	}
	builtins["stream_context_get_options"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewHash()
		},
	}
	builtins["stream_set_timeout"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			if sr, ok := params.Args[0].(*object.SocketResource); ok {
				sec := toInt64(params.Args[1])
				var usec int64
				if len(params.Args) >= 3 {
					usec = toInt64(params.Args[2])
				}
				sr.Timeout = time.Duration(sec)*time.Second + time.Duration(usec)*time.Microsecond
				sr.Conn.SetDeadline(time.Now().Add(sr.Timeout))
				return object.TRUE
			}
			return object.FALSE
		},
	}
	builtins["stream_get_meta_data"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			result := object.NewHash()
			if len(params.Args) >= 1 {
				if sr, ok := params.Args[0].(*object.SocketResource); ok {
					if sr.TimedOut {
						hashSetKV(result, "timed_out", object.TRUE)
					} else {
						hashSetKV(result, "timed_out", object.FALSE)
					}
					if sr.Eof {
						hashSetKV(result, "eof", object.TRUE)
					} else {
						hashSetKV(result, "eof", object.FALSE)
					}
					hashSetKV(result, "blocked", object.TRUE)
					hashSetKV(result, "unread_bytes", &object.Integer{Value: 0})
					hashSetKV(result, "stream_type", &object.String{Value: "tcp_socket/ssl"})
					hashSetKV(result, "wrapper_type", &object.String{Value: ""})
					hashSetKV(result, "mode", &object.String{Value: "r+"})
					hashSetKV(result, "seekable", object.FALSE)
					return result
				}
				if _, ok := params.Args[0].(*object.FileResource); ok {
					hashSetKV(result, "timed_out", object.FALSE)
					hashSetKV(result, "blocked", object.TRUE)
					hashSetKV(result, "eof", object.FALSE)
					hashSetKV(result, "unread_bytes", &object.Integer{Value: 0})
					hashSetKV(result, "stream_type", &object.String{Value: "STDIO"})
					hashSetKV(result, "wrapper_type", &object.String{Value: "plainfile"})
					hashSetKV(result, "mode", &object.String{Value: "r"})
					hashSetKV(result, "seekable", object.TRUE)
					return result
				}
			}
			hashSetKV(result, "timed_out", object.FALSE)
			hashSetKV(result, "blocked", object.TRUE)
			hashSetKV(result, "eof", object.FALSE)
			return result
		},
	}
	builtins["stream_get_contents"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			args := params.Args
			if len(args) < 1 {
				return object.FALSE
			}
			fr, ok := args[0].(*object.FileResource)
			if !ok {
				// (cleaned comment)
				if s, ok := args[0].(*object.String); ok {
					data, err := os.ReadFile(s.Value)
					if err != nil {
						return object.FALSE
					}
					return &object.String{Value: string(data)}
				}
				return object.FALSE
			}
			if fr.File == nil {
				return object.FALSE
			}
			// Optional maxLength (arg 1) and offset (arg 2)
			if len(args) >= 3 {
				offset := toInt64(args[2])
				fr.File.Seek(offset, 0)
			}
			var data []byte
			var err error
			if len(args) >= 2 {
				maxLen := toInt64(args[1])
				if maxLen >= 0 {
					data = make([]byte, maxLen)
					n, readErr := fr.File.Read(data)
					data = data[:n]
					err = readErr
				} else {
					data, err = io.ReadAll(fr.File)
				}
			} else {
				data, err = io.ReadAll(fr.File)
			}
			if err != nil && len(data) == 0 {
				return object.FALSE
			}
			return &object.String{Value: string(data)}
		},
	}
	builtins["stream_get_wrappers"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray([]object.Object{
				&object.String{Value: "file"},
				&object.String{Value: "http"},
				&object.String{Value: "https"},
				&object.String{Value: "php"},
			})
		},
	}
	builtins["stream_get_transports"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray([]object.Object{
				&object.String{Value: "tcp"},
				&object.String{Value: "udp"},
			})
		},
	}
	builtins["stream_get_filters"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray(nil)
		},
	}
	builtins["stream_is_local"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE
		},
	}
}
