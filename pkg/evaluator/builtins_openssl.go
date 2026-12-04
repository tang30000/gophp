package evaluator

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"github.com/tang30000/gophp/pkg/object"
	"strings"
)

func registerOpensslBuiltins(builtins map[string]*object.Builtin) {
	opensslStubs := []string{
		"openssl_csr_export", "openssl_csr_export_to_file",
		"openssl_csr_get_public_key", "openssl_csr_get_subject", "openssl_csr_new",
		"openssl_csr_sign", "openssl_dh_compute_key",
		"openssl_digest", "openssl_error_string",
		"openssl_free_key", "openssl_get_cert_locations",
		"openssl_get_curve_names",
		"openssl_get_privatekey", "openssl_get_publickey",
		"openssl_open", "openssl_pbkdf2", "openssl_pkcs12_export",
		"openssl_pkcs12_export_to_file", "openssl_pkcs12_read",
		"openssl_pkcs7_decrypt", "openssl_pkcs7_encrypt", "openssl_pkcs7_sign",
		"openssl_pkcs7_verify", "openssl_pkey_export", "openssl_pkey_export_to_file",
		"openssl_pkey_free", "openssl_pkey_get_details", "openssl_pkey_get_private",
		"openssl_pkey_get_public", "openssl_pkey_new",
		"openssl_private_decrypt", "openssl_private_encrypt",
		"openssl_public_decrypt", "openssl_public_encrypt",
		"openssl_seal", "openssl_sign",
		"openssl_spki_export", "openssl_spki_export_challenge",
		"openssl_spki_new", "openssl_spki_verify", "openssl_verify",
		"openssl_x509_check_private_key", "openssl_x509_checkpurpose",
		"openssl_x509_export", "openssl_x509_export_to_file",
		"openssl_x509_fingerprint", "openssl_x509_free", "openssl_x509_parse",
		"openssl_x509_read",
	}
	for _, name := range opensslStubs {
		builtins[name] = &object.Builtin{
			Fn: func(params object.BuiltinParams) object.Object {
				return object.FALSE
			},
		}
	}

	// openssl_cipher_iv_length(string $cipher_algo): int|false
	builtins["openssl_cipher_iv_length"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			method := strings.ToUpper(eval.objectToString(params.Args[0], params.Env, params.Writer))
			switch method {
			case "AES-128-CBC", "AES-256-CBC", "AES-128-CFB", "AES-256-CFB":
				return &object.Integer{Value: 16}
			case "AES-128-ECB", "AES-256-ECB":
				return &object.Integer{Value: 0}
			default:
				return object.FALSE
			}
		},
	}

	// openssl_encrypt(string $data, string $cipher_algo, string $passphrase, int $options = 0, string $iv = ""): string|false
	builtins["openssl_encrypt"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			data := eval.objectToString(params.Args[0], params.Env, params.Writer)
			method := strings.ToUpper(eval.objectToString(params.Args[1], params.Env, params.Writer))
			key := eval.objectToString(params.Args[2], params.Env, params.Writer)

			options := int64(0)
			if len(params.Args) > 3 {
				options = toInt64(params.Args[3])
			}
			iv := ""
			if len(params.Args) > 4 {
				iv = eval.objectToString(params.Args[4], params.Env, params.Writer)
			}

			var keySize int
			switch method {
			case "AES-128-CBC":
				keySize = 16
			case "AES-256-CBC":
				keySize = 32
			default:
				return object.FALSE
			}

			// Pad or truncate key to required size (PHP behavior)
			keyBytes := make([]byte, keySize)
			copy(keyBytes, []byte(key))

			// Pad or generate IV
			ivBytes := make([]byte, aes.BlockSize)
			if iv != "" {
				copy(ivBytes, []byte(iv))
			}

			// PKCS7 padding
			plaintext := []byte(data)
			if options&1 == 0 || true { // Always pad for CBC
				padding := aes.BlockSize - len(plaintext)%aes.BlockSize
				for i := 0; i < padding; i++ {
					plaintext = append(plaintext, byte(padding))
				}
			}

			block, err := aes.NewCipher(keyBytes)
			if err != nil {
				return object.FALSE
			}

			ciphertext := make([]byte, len(plaintext))
			mode := cipher.NewCBCEncrypter(block, ivBytes)
			mode.CryptBlocks(ciphertext, plaintext)

			// OPENSSL_RAW_DATA = 1
			if options&1 != 0 {
				return &object.String{Value: string(ciphertext)}
			}
			// Default: base64 encoded
			return &object.String{Value: base64.StdEncoding.EncodeToString(ciphertext)}
		},
	}

	// openssl_decrypt(string $data, string $cipher_algo, string $passphrase, int $options = 0, string $iv = ""): string|false
	builtins["openssl_decrypt"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			data := eval.objectToString(params.Args[0], params.Env, params.Writer)
			method := strings.ToUpper(eval.objectToString(params.Args[1], params.Env, params.Writer))
			key := eval.objectToString(params.Args[2], params.Env, params.Writer)

			options := int64(0)
			if len(params.Args) > 3 {
				options = toInt64(params.Args[3])
			}
			iv := ""
			if len(params.Args) > 4 {
				iv = eval.objectToString(params.Args[4], params.Env, params.Writer)
			}

			var keySize int
			switch method {
			case "AES-128-CBC":
				keySize = 16
			case "AES-256-CBC":
				keySize = 32
			default:
				return object.FALSE
			}

			// Pad or truncate key
			keyBytes := make([]byte, keySize)
			copy(keyBytes, []byte(key))

			// Decode input
			var ciphertext []byte
			if options&1 != 0 {
				// OPENSSL_RAW_DATA
				ciphertext = []byte(data)
			} else {
				var err error
				ciphertext, err = base64.StdEncoding.DecodeString(data)
				if err != nil {
					return object.FALSE
				}
			}

			if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
				return object.FALSE
			}

			// Pad or use IV
			ivBytes := make([]byte, aes.BlockSize)
			if iv != "" {
				copy(ivBytes, []byte(iv))
			}

			block, err := aes.NewCipher(keyBytes)
			if err != nil {
				return object.FALSE
			}

			plaintext := make([]byte, len(ciphertext))
			mode := cipher.NewCBCDecrypter(block, ivBytes)
			mode.CryptBlocks(plaintext, ciphertext)

			// Remove PKCS7 padding
			if len(plaintext) > 0 {
				padLen := int(plaintext[len(plaintext)-1])
				if padLen > 0 && padLen <= aes.BlockSize && padLen <= len(plaintext) {
					valid := true
					for i := 0; i < padLen; i++ {
						if plaintext[len(plaintext)-1-i] != byte(padLen) {
							valid = false
							break
						}
					}
					if valid {
						plaintext = plaintext[:len(plaintext)-padLen]
					}
				}
			}

			return &object.String{Value: string(plaintext)}
		},
	}

	builtins["openssl_random_pseudo_bytes"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			length := int(toInt64(params.Args[0]))
			if length <= 0 {
				return object.FALSE
			}
			buf := make([]byte, length)
			rand.Read(buf)
			return &object.String{Value: string(buf)}
		},
	}
	builtins["openssl_get_cipher_methods"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray([]object.Object{
				&object.String{Value: "AES-128-CBC"},
				&object.String{Value: "AES-256-CBC"},
			})
		},
	}
	builtins["openssl_get_md_methods"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray([]object.Object{
				&object.String{Value: "sha256"},
				&object.String{Value: "sha1"},
				&object.String{Value: "md5"},
			})
		},
	}
}
