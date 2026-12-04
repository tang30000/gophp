package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
)

func registerSocketBuiltins(builtins map[string]*object.Builtin) {
	socketStubs := []string{
		"socket_accept", "socket_bind", "socket_clear_error", "socket_close",
		"socket_cmsg_space", "socket_connect", "socket_create",
		"socket_create_listen", "socket_create_pair", "socket_export_stream",
		"socket_get_option", "socket_get_status", "socket_getopt",
		"socket_getpeername", "socket_getsockname", "socket_import_stream",
		"socket_last_error", "socket_listen", "socket_read", "socket_recv",
		"socket_recvfrom", "socket_recvmsg", "socket_select", "socket_send",
		"socket_sendmsg", "socket_sendto", "socket_set_block",
		"socket_set_blocking", "socket_set_nonblock", "socket_set_option",
		"socket_set_timeout", "socket_setopt", "socket_shutdown",
		"socket_strerror", "socket_write",
		"fsockopen", "pfsockopen",
	}
	for _, name := range socketStubs {
		builtins[name] = &object.Builtin{
			Fn: func(params object.BuiltinParams) object.Object {
				return object.FALSE
			},
		}
	}
}
