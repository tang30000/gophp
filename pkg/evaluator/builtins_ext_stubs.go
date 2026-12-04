package evaluator

import "github.com/tang30000/gophp/pkg/object"

func registerMcryptBuiltins(builtins map[string]*object.Builtin) {
	s := []string{"mcrypt_create_iv", "mcrypt_decrypt", "mcrypt_enc_get_algorithms_name", "mcrypt_enc_get_block_size", "mcrypt_enc_get_iv_size", "mcrypt_enc_get_key_size", "mcrypt_enc_get_modes_name", "mcrypt_enc_get_supported_key_sizes", "mcrypt_enc_is_block_algorithm", "mcrypt_enc_is_block_algorithm_mode", "mcrypt_enc_is_block_mode", "mcrypt_enc_self_test", "mcrypt_encrypt", "mcrypt_generic", "mcrypt_generic_deinit", "mcrypt_generic_init", "mcrypt_get_block_size", "mcrypt_get_cipher_name", "mcrypt_get_iv_size", "mcrypt_get_key_size", "mcrypt_list_algorithms", "mcrypt_list_modes", "mcrypt_module_close", "mcrypt_module_get_algo_block_size", "mcrypt_module_get_algo_key_size", "mcrypt_module_get_supported_key_sizes", "mcrypt_module_is_block_algorithm", "mcrypt_module_is_block_algorithm_mode", "mcrypt_module_is_block_mode", "mcrypt_module_open", "mcrypt_module_self_test", "mdecrypt_generic"}
	for _, n := range s {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
}

func registerTidyBuiltins(builtins map[string]*object.Builtin) {
	s := []string{"tidy_access_count", "tidy_clean_repair", "tidy_config_count", "tidy_diagnose", "tidy_error_count", "tidy_get_body", "tidy_get_config", "tidy_get_error_buffer", "tidy_get_head", "tidy_get_html", "tidy_get_html_ver", "tidy_get_output", "tidy_get_release", "tidy_get_root", "tidy_get_status", "tidy_getopt", "tidy_is_xhtml", "tidy_is_xml", "tidy_parse_file", "tidy_parse_string", "tidy_repair_file", "tidy_repair_string", "tidy_warning_count"}
	for _, n := range s {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
}

func registerZipBuiltins(builtins map[string]*object.Builtin) {
	s := []string{"zip_close", "zip_entry_close", "zip_entry_compressedsize", "zip_entry_compressionmethod", "zip_entry_filesize", "zip_entry_name", "zip_entry_open", "zip_entry_read", "zip_open", "zip_read"}
	for _, n := range s {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
}

func registerWddxBuiltins(builtins map[string]*object.Builtin) {
	s := []string{"wddx_add_vars", "wddx_deserialize", "wddx_packet_end", "wddx_packet_start", "wddx_serialize_value", "wddx_serialize_vars"}
	for _, n := range s {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
}

func registerMailBuiltins(builtins map[string]*object.Builtin) {
	// mail() stub: GoPHP does not support native mail sending
	builtins["mail"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
}
