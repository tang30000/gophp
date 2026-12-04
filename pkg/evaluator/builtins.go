package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
)

var builtins map[string]*object.Builtin

// registerBuiltin registers a single builtin function, panicking if the name is already taken.
// All registerXxxBuiltins functions should use this instead of direct map assignment.
func registerBuiltin(m map[string]*object.Builtin, name string, b *object.Builtin) {
	if _, exists := m[name]; exists {
		panic(fmt.Sprintf("DUPLICATE builtin registration: '%s' is already registered", name))
	}
	m[name] = b
}

// loadedExtensions is the single source of truth for all PHP extensions
// reported by extension_loaded(), get_loaded_extensions(), and phpinfo().
var loadedExtensions = []string{
	"Core", "standard", "date", "pcre", "json", "hash", "zlib",
	"filter", "openssl", "mbstring", "session", "mysqli", "pdo",
	"tokenizer", "xml", "dom", "simplexml", "libxml",
	"ctype", "iconv", "xmlreader", "xmlwriter",
	"curl", "fileinfo", "gd", "imagick", "zip", "exif", "intl", "apcu",
}

func init() {
	builtins = make(map[string]*object.Builtin)

	// Register all specialized builtins
	registerCoreBuiltins(builtins)
	registerStringBuiltins(builtins)
	registerArrayBuiltins(builtins)
	registerFSBuiltins(builtins)
	registerMathBuiltins(builtins)
	registerDateTimeBuiltins(builtins)
	registerSystemBuiltins(builtins)
	registerTypeBuiltins(builtins)
	registerSessionBuiltins(builtins)
	registerMiscBuiltins(builtins)
	registerNetworkBuiltins(builtins)
	registerReflectionBuiltins(builtins)
	registerAutoloadBuiltins(builtins)
	registerPCREBuiltins(builtins)
	registerCTypeBuiltins(builtins)
	registerFilterBuiltins(builtins)
	registerHashBuiltins(builtins)
	registerCalendarBuiltins(builtins)
	registerBCMathBuiltins(builtins)
	registerOBBuiltins(builtins)
	registerMBBuiltins(builtins)
	registerImageBuiltins(builtins)
	registerImapBuiltins(builtins)
	registerOpensslBuiltins(builtins)
	registerSocketBuiltins(builtins)
	registerStreamBuiltins(builtins)
	registerXMLBuiltins(builtins)
	registerMcryptBuiltins(builtins)
	registerTidyBuiltins(builtins)
	registerZipBuiltins(builtins)
	registerWddxBuiltins(builtins)
	registerMailBuiltins(builtins)
	registerTokenBuiltins(builtins)
	registerRemainingBuiltins(builtins)
	registerMySQLiBuiltins(builtins)
	registerCurlBuiltins(builtins)
	registerFileinfoBuiltins(builtins)
	registerGDBuiltins(builtins)
	registerExifBuiltins(builtins) // After image stubs so real implementations win
	registerIntlBuiltins(builtins)
	registerAPCuBuiltins(builtins)

}
