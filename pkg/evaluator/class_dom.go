package evaluator

import (
	"encoding/xml"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"strings"
	"sync"
)

// ============================================================================
// DOMDocument / DOMElement / DOMNodeList implementation
// Using Go's encoding/xml to parse XML and expose PHP-like DOM APIs
// ============================================================================

// DOMNode represents a node in the DOM tree
type DOMNode struct {
	TagName    string
	Attributes map[string]string
	Children   []*DOMNode
	Text       string // text content (nodeValue)
	Parent     *DOMNode
}

// getElementsByTagName recursively finds all descendant elements with the given tag
func (n *DOMNode) getElementsByTagName(tag string) []*DOMNode {
	var results []*DOMNode
	for _, child := range n.Children {
		if child.TagName == tag {
			results = append(results, child)
		}
		results = append(results, child.getElementsByTagName(tag)...)
	}
	return results
}

// getNodeValue returns the concatenation of all text content of this node and descendants
func (n *DOMNode) getNodeValue() string {
	if len(n.Children) == 0 {
		return n.Text
	}
	var sb strings.Builder
	sb.WriteString(n.Text)
	for _, child := range n.Children {
		sb.WriteString(child.getNodeValue())
	}
	return sb.String()
}

// parseXML parses an XML string into a DOMNode tree
func parseXML(xmlData string) (*DOMNode, error) {
	decoder := xml.NewDecoder(strings.NewReader(xmlData))
	// Disable strict mode to handle DTD references etc.
	decoder.Strict = false
	decoder.AutoClose = xml.HTMLAutoClose

	root := &DOMNode{TagName: "#document", Attributes: make(map[string]string)}
	stack := []*DOMNode{root}

	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			// Try to continue despite errors (like missing DTD)
			continue
		}

		switch t := tok.(type) {
		case xml.StartElement:
			node := &DOMNode{
				TagName:    t.Name.Local,
				Attributes: make(map[string]string),
				Parent:     stack[len(stack)-1],
			}
			for _, attr := range t.Attr {
				node.Attributes[attr.Name.Local] = attr.Value
			}
			stack[len(stack)-1].Children = append(stack[len(stack)-1].Children, node)
			stack = append(stack, node)

		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}

		case xml.CharData:
			if len(stack) > 0 {
				current := stack[len(stack)-1]
				current.Text += string(t)
			}

		case xml.Comment:
			// Ignore comments

		case xml.ProcInst:
			// Ignore processing instructions

		case xml.Directive:
			// Ignore directives (DOCTYPE etc.)
		}
	}

	return root, nil
}

// stripHTMLTags removes HTML tags from a string, returning only text content
func stripHTMLTags(s string) string {
	var result strings.Builder
	inTag := false
	for _, r := range s {
		if r == '<' {
			inTag = true
			continue
		}
		if r == '>' {
			inTag = false
			continue
		}
		if !inTag {
			result.WriteRune(r)
		}
	}
	return result.String()
}

// ============================================================================
// DOMDocument class registration with methods
// ============================================================================

var (
	domImplOnce          sync.Once
	domDocClassImpl      *object.Class
	domElemClassImpl     *object.Class
	domNodeClassImpl     *object.Class
	domNodeListClassImpl *object.Class
	domTextClassImpl     *object.Class
	domCommentClassImpl  *object.Class
)

func RegisterDOMClassesImpl(e *Evaluator, env *object.Environment) {
	domImplOnce.Do(func() {
		domNodeClassImpl = &object.Class{
			Name:       "DOMNode",
			Methods:    make(map[string]*object.Function),
			Properties: make(map[string]object.Object),
		}

		domDocClassImpl = &object.Class{
			Name:       "DOMDocument",
			Methods:    make(map[string]*object.Function),
			Properties: make(map[string]object.Object),
			Parent:     domNodeClassImpl,
		}

		domElemClassImpl = &object.Class{
			Name:       "DOMElement",
			Methods:    make(map[string]*object.Function),
			Properties: make(map[string]object.Object),
			Parent:     domNodeClassImpl,
		}
		domNodeListClassImpl = &object.Class{
			Name:       "DOMNodeList",
			Methods:    make(map[string]*object.Function),
			Properties: make(map[string]object.Object),
		}
		domTextClassImpl = &object.Class{
			Name:       "DOMText",
			Methods:    make(map[string]*object.Function),
			Properties: make(map[string]object.Object),
			Parent:     domNodeClassImpl,
		}
		domCommentClassImpl = &object.Class{
			Name:       "DOMComment",
			Methods:    make(map[string]*object.Function),
			Properties: make(map[string]object.Object),
			Parent:     domNodeClassImpl,
		}
		// No methods registered here - they are handled natively
		// via handleDOMMethod() which catches MissingMember calls
	})

	env.SetClass("DOMNode", domNodeClassImpl)
	env.SetClass("DOMDocument", domDocClassImpl)
	env.SetClass("DOMNodeList", domNodeListClassImpl)
	env.SetClass("DOMElement", domElemClassImpl)
	env.SetClass("DOMText", domTextClassImpl)
	env.SetClass("DOMComment", domCommentClassImpl)
}

// isDOMMethod checks if a method call is a DOM method and handles it
func (e *Evaluator) handleDOMMethod(instance *object.Instance, method string, args []object.Object, env *object.Environment, out io.Writer) (object.Object, bool) {
	className := ""
	if instance.Class != nil {
		className = instance.Class.Name
	}

	methodLower := strings.ToLower(method)

	switch className {
	case "DOMDocument":
		switch methodLower {
		case "loadxml":
			if len(args) < 1 {
				return object.FALSE, true
			}
			xmlStr := e.objectToString(args[0], env, out)
			doc, err := parseXML(xmlStr)
			if err != nil {
				return object.FALSE, true
			}
			// Store the parsed DOM tree in the instance
			instance.Properties["__dom_node"] = &object.Resource{TypeName: "dom_node", Data: doc}
			return object.TRUE, true

		case "loadhtml":
			if len(args) < 1 {
				return object.FALSE, true
			}
			htmlStr := e.objectToString(args[0], env, out)
			// Build a minimal DOM tree: #document -> html -> body -> #text
			// Go's encoding/xml parser can hang on real HTML, so we create a simple structure
			textContent := stripHTMLTags(htmlStr)
			textNode := &DOMNode{
				TagName:    "#text",
				Attributes: make(map[string]string),
				Text:       textContent,
			}
			bodyNode := &DOMNode{
				TagName:    "body",
				Attributes: make(map[string]string),
				Children:   []*DOMNode{textNode},
			}
			textNode.Parent = bodyNode
			htmlNode := &DOMNode{
				TagName:    "html",
				Attributes: make(map[string]string),
				Children:   []*DOMNode{bodyNode},
			}
			bodyNode.Parent = htmlNode
			doc := &DOMNode{
				TagName:    "#document",
				Attributes: make(map[string]string),
				Children:   []*DOMNode{htmlNode},
			}
			htmlNode.Parent = doc
			instance.Properties["__dom_node"] = &object.Resource{TypeName: "dom_node", Data: doc}
			// Also set documentElement for PHP compatibility
			docElemInst := &object.Instance{
				Class:      domElemClassImpl,
				Properties: make(map[string]object.Object),
			}
			docElemInst.Properties["__dom_node"] = &object.Resource{TypeName: "dom_node", Data: htmlNode}
			instance.Properties["documentElement"] = docElemInst
			return object.TRUE, true

		case "getelementsbytagname":
			if len(args) < 1 {
				return object.NewArray(nil), true
			}
			tagName := e.objectToString(args[0], env, out)
			res, ok := instance.Properties["__dom_node"]
			if !ok {
				return e.createDOMNodeList(nil), true
			}
			domRes, ok := res.(*object.Resource)
			if !ok {
				return e.createDOMNodeList(nil), true
			}
			node, ok := domRes.Data.(*DOMNode)
			if !ok {
				return e.createDOMNodeList(nil), true
			}
			elements := node.getElementsByTagName(tagName)
			return e.createDOMNodeList(elements), true
		}

	case "DOMElement":
		switch methodLower {
		case "getattribute":
			if len(args) < 1 {
				return &object.String{Value: ""}, true
			}
			attrName := e.objectToString(args[0], env, out)
			res, ok := instance.Properties["__dom_node"]
			if !ok {
				return &object.String{Value: ""}, true
			}
			domRes, ok := res.(*object.Resource)
			if !ok {
				return &object.String{Value: ""}, true
			}
			node, ok := domRes.Data.(*DOMNode)
			if !ok {
				return &object.String{Value: ""}, true
			}
			val := node.Attributes[attrName]
			return &object.String{Value: val}, true

		case "getelementsbytagname":
			if len(args) < 1 {
				return e.createDOMNodeList(nil), true
			}
			tagName := e.objectToString(args[0], env, out)
			res, ok := instance.Properties["__dom_node"]
			if !ok {
				return e.createDOMNodeList(nil), true
			}
			domRes, ok := res.(*object.Resource)
			if !ok {
				return e.createDOMNodeList(nil), true
			}
			node, ok := domRes.Data.(*DOMNode)
			if !ok {
				return e.createDOMNodeList(nil), true
			}
			elements := node.getElementsByTagName(tagName)
			return e.createDOMNodeList(elements), true
		}

	case "DOMNodeList":
		switch methodLower {
		case "item":
			if len(args) < 1 {
				return object.NULL, true
			}
			idx := toInt64(args[0])
			items, ok := instance.Properties["__items"]
			if !ok {
				return object.NULL, true
			}
			arr, ok := items.(*object.Array)
			if !ok || int(idx) >= len(arr.Data.Elements) {
				return object.NULL, true
			}
			return arr.Data.Elements[int(idx)], true
		case "count":
			items, ok := instance.Properties["__items"]
			if !ok {
				return &object.Integer{Value: 0}, true
			}
			arr, ok := items.(*object.Array)
			if !ok {
				return &object.Integer{Value: 0}, true
			}
			return &object.Integer{Value: int64(len(arr.Data.Elements))}, true
		}
	}

	return nil, false
}

// createDOMNodeList creates a DOMNodeList instance wrapping DOMElement instances
func (e *Evaluator) createDOMNodeList(nodes []*DOMNode) *object.Instance {
	arr := object.NewArray(nil)
	if nodes != nil {
		for _, node := range nodes {
			// Use DOMText class for text nodes, DOMElement for others
			classToUse := domElemClassImpl
			if node.TagName == "#text" {
				classToUse = domTextClassImpl
			}
			elem := &object.Instance{
				Class:      classToUse,
				Properties: make(map[string]object.Object),
			}
			elem.Properties["__dom_node"] = &object.Resource{TypeName: "dom_node", Data: node}
			elem.Properties["nodeValue"] = &object.String{Value: node.getNodeValue()}
			elem.Properties["tagName"] = &object.String{Value: node.TagName}
			elem.Properties["nodeName"] = &object.String{Value: node.TagName}
			arr.Data.Elements = append(arr.Data.Elements, elem)
		}
	}

	nodeList := &object.Instance{
		Class:      domNodeListClassImpl,
		Properties: make(map[string]object.Object),
	}
	nodeList.Properties["__items"] = arr
	nodeList.Properties["length"] = &object.Integer{Value: int64(len(arr.Data.Elements))}
	return nodeList
}

// getDOMProperty handles property access on DOM instances
func (e *Evaluator) getDOMProperty(instance *object.Instance, prop string) (object.Object, bool) {
	className := ""
	if instance.Class != nil {
		className = instance.Class.Name
	}

	// Handle DOMNodeList properties
	if className == "DOMNodeList" {
		switch prop {
		case "length":
			if v, ok := instance.Properties["length"]; ok {
				return v, true
			}
			return &object.Integer{Value: 0}, true
		}
		return nil, false
	}

	if className != "DOMElement" && className != "DOMDocument" && className != "DOMNode" && className != "DOMText" && className != "DOMComment" {
		return nil, false
	}

	// Helper to get the underlying DOMNode
	getDOMNode := func() *DOMNode {
		res, ok := instance.Properties["__dom_node"]
		if !ok {
			return nil
		}
		domRes, ok := res.(*object.Resource)
		if !ok {
			return nil
		}
		node, ok := domRes.Data.(*DOMNode)
		if !ok {
			return nil
		}
		return node
	}

	switch prop {
	case "nodeValue", "textContent":
		node := getDOMNode()
		if node == nil {
			return &object.String{Value: ""}, true
		}
		return &object.String{Value: node.getNodeValue()}, true

	case "tagName", "nodeName":
		node := getDOMNode()
		if node == nil {
			return &object.String{Value: ""}, true
		}
		return &object.String{Value: node.TagName}, true

	case "childNodes":
		node := getDOMNode()
		if node == nil {
			return e.createDOMNodeList(nil), true
		}
		return e.createDOMNodeList(node.Children), true

	case "firstChild":
		node := getDOMNode()
		if node == nil || len(node.Children) == 0 {
			return object.NULL, true
		}
		child := node.Children[0]
		elem := &object.Instance{
			Class:      domElemClassImpl,
			Properties: make(map[string]object.Object),
		}
		elem.Properties["__dom_node"] = &object.Resource{TypeName: "dom_node", Data: child}
		return elem, true

	case "parentNode":
		node := getDOMNode()
		if node == nil || node.Parent == nil {
			return object.NULL, true
		}
		parent := &object.Instance{
			Class:      domElemClassImpl,
			Properties: make(map[string]object.Object),
		}
		parent.Properties["__dom_node"] = &object.Resource{TypeName: "dom_node", Data: node.Parent}
		return parent, true

	case "previousSibling", "nextSibling":
		return object.NULL, true

	case "ownerDocument":
		return object.NULL, true

	case "nodeType":
		node := getDOMNode()
		if node == nil {
			return &object.Integer{Value: 1}, true // ELEMENT_NODE
		}
		if node.TagName == "#text" {
			return &object.Integer{Value: 3}, true // TEXT_NODE
		}
		return &object.Integer{Value: 1}, true // ELEMENT_NODE

	case "documentElement":
		// Already set in properties by loadHTML
		if v, ok := instance.Properties["documentElement"]; ok {
			return v, true
		}
		// Fallback: return first child
		node := getDOMNode()
		if node != nil && len(node.Children) > 0 {
			elem := &object.Instance{
				Class:      domElemClassImpl,
				Properties: make(map[string]object.Object),
			}
			elem.Properties["__dom_node"] = &object.Resource{TypeName: "dom_node", Data: node.Children[0]}
			return elem, true
		}
		return object.NULL, true
	}

	return nil, false
}
