package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
)

func registerXMLBuiltins(builtins map[string]*object.Builtin) {
	xmlStubs := []string{
		"xml_error_string", "xml_get_current_byte_index",
		"xml_get_current_column_number", "xml_get_current_line_number",
		"xml_get_error_code", "xml_parse", "xml_parse_into_struct",
		"xml_parser_create", "xml_parser_create_ns", "xml_parser_free",
		"xml_parser_get_option", "xml_parser_set_option",
		"xml_set_character_data_handler", "xml_set_default_handler",
		"xml_set_element_handler", "xml_set_end_namespace_decl_handler",
		"xml_set_external_entity_ref_handler", "xml_set_notation_decl_handler",
		"xml_set_object", "xml_set_processing_instruction_handler",
		"xml_set_start_namespace_decl_handler",
		"xml_set_unparsed_entity_decl_handler",
		"xmlwriter_end_attribute", "xmlwriter_end_cdata",
		"xmlwriter_end_comment", "xmlwriter_end_document",
		"xmlwriter_end_dtd", "xmlwriter_end_dtd_attlist",
		"xmlwriter_end_dtd_element", "xmlwriter_end_dtd_entity",
		"xmlwriter_end_element", "xmlwriter_end_pi",
		"xmlwriter_flush", "xmlwriter_full_end_element",
		"xmlwriter_open_memory", "xmlwriter_open_uri",
		"xmlwriter_output_memory", "xmlwriter_set_indent",
		"xmlwriter_set_indent_string", "xmlwriter_start_attribute",
		"xmlwriter_start_attribute_ns", "xmlwriter_start_cdata",
		"xmlwriter_start_comment", "xmlwriter_start_document",
		"xmlwriter_start_dtd", "xmlwriter_start_dtd_attlist",
		"xmlwriter_start_dtd_element", "xmlwriter_start_dtd_entity",
		"xmlwriter_start_element", "xmlwriter_start_element_ns",
		"xmlwriter_start_pi", "xmlwriter_text",
		"xmlwriter_write_attribute", "xmlwriter_write_attribute_ns",
		"xmlwriter_write_cdata", "xmlwriter_write_comment",
		"xmlwriter_write_dtd", "xmlwriter_write_dtd_attlist",
		"xmlwriter_write_dtd_element", "xmlwriter_write_dtd_entity",
		"xmlwriter_write_element", "xmlwriter_write_element_ns",
		"xmlwriter_write_pi", "xmlwriter_write_raw",
		"simplexml_import_dom", "simplexml_load_file", "simplexml_load_string",
		"dom_import_simplexml",
		"libxml_clear_errors", "libxml_disable_entity_loader",
		"libxml_get_errors", "libxml_get_last_error",
		"libxml_set_external_entity_loader", "libxml_set_streams_context",
		"libxml_use_internal_errors",
	}
	for _, name := range xmlStubs {
		builtins[name] = &object.Builtin{
			Fn: func(params object.BuiltinParams) object.Object {
				return object.FALSE
			},
		}
	}
	builtins["libxml_use_internal_errors"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.FALSE
		},
	}
	builtins["libxml_clear_errors"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NULL
		},
	}
	builtins["libxml_get_errors"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray(nil)
		},
	}
	builtins["xml_parser_create"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.FALSE
		},
	}
}
