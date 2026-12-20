/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"fmt"
	"mime"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.bison9.com/mcpfusion/global"
)

// The deliveries a command's document block may ask a host for.
const (
	documentDeliverReturn = "return"
	documentDeliverShow   = "show"
	documentDeliverFile   = "file"
)

// documentPlaceholderRe matches a "{name}" placeholder in a document file
// name.
var documentPlaceholderRe = regexp.MustCompile(`\{([^{}]*)\}`)

// The placeholders a document file name may use besides parameter names,
// with the layout of the time of the call each is replaced with.
var documentTimePlaceholders = map[string]string{
	"date":     "20060102",
	"datetime": "20060102-1504",
}

// documentNow returns the time a document's name is stamped with.
var documentNow = time.Now

// documentNameUnsafeRe matches every run of characters a parameter value may
// not put into a file name.
var documentNameUnsafeRe = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// documentMIMETypes are the content types of the extensions commands most
// often write, so they do not depend on the system's MIME tables.
var documentMIMETypes = map[string]string{
	".md":   "text/markdown",
	".txt":  "text/plain",
	".csv":  "text/csv",
	".json": "application/json",
	".html": "text/html",
	".xml":  "application/xml",
	".pdf":  "application/pdf",
}

// validateDocument checks the command's document block, if it has one.
func (c *CommandConfig) validateDocument() error {
	d := c.Document
	if d == nil {
		return nil
	}
	if strings.TrimSpace(d.Filename) == "" {
		return fmt.Errorf("document.filename is required")
	}
	if strings.ContainsAny(d.Filename, `/\`) {
		return fmt.Errorf("document.filename %q must be a file name, not a path", d.Filename)
	}
	for _, m := range documentPlaceholderRe.FindAllStringSubmatch(d.Filename, -1) {
		if _, ok := documentTimePlaceholders[m[1]]; !ok && !c.hasParameter(m[1]) {
			return fmt.Errorf("document.filename %q names {%s}, which is not a parameter of the command, {date} or {datetime}", d.Filename, m[1])
		}
	}
	switch d.Deliver {
	case "", documentDeliverReturn, documentDeliverShow, documentDeliverFile:
	default:
		return fmt.Errorf("document.deliver %q must be %q, %q or %q",
			d.Deliver, documentDeliverReturn, documentDeliverShow, documentDeliverFile)
	}
	return nil
}

// hasParameter reports whether the command has a parameter called name.
func (c *CommandConfig) hasParameter(name string) bool {
	for i := range c.Parameters {
		if c.Parameters[i].Name == name {
			return true
		}
	}
	return false
}

// documentFor returns stdout as the command's document, named from the
// document block and the call's arguments.
func (c *CommandConfig) documentFor(args map[string]any, stdout string) global.Document {
	name := c.documentName(args)
	return global.Document{
		Name:     name,
		MIMEType: c.documentMIMEType(name),
		Data:     []byte(stdout),
	}
}

// documentName fills the file name's placeholders from args, falling back
// to each parameter's default; a static parameter always uses its default. {date} and {datetime}, unless the command has
// a parameter of that name, are the local time of the call as YYYYMMDD and
// YYYYMMDD-HHMM. A value contributes only letters, digits, "_" and "-", so
// an argument cannot add a path or an extension.
func (c *CommandConfig) documentName(args map[string]any) string {
	now := documentNow()
	name := documentPlaceholderRe.ReplaceAllStringFunc(c.Document.Filename, func(match string) string {
		param := match[1 : len(match)-1]
		if layout, ok := documentTimePlaceholders[param]; ok && !c.hasParameter(param) {
			return now.Format(layout)
		}
		var value any
		var ok bool
		if !c.isStatic(param) {
			value, ok = args[param]
		}
		if !ok || value == nil {
			value = c.parameterDefault(param)
		}
		if value == nil {
			return ""
		}
		return strings.Trim(documentNameUnsafeRe.ReplaceAllString(fmt.Sprint(value), "-"), "-")
	})
	return name
}

// isStatic reports whether the parameter called name is static, so its value
// comes from the configuration and never from the arguments.
func (c *CommandConfig) isStatic(name string) bool {
	for i := range c.Parameters {
		if c.Parameters[i].Name == name {
			return c.Parameters[i].Static
		}
	}
	return false
}

// parameterDefault returns the default of the parameter called name, or nil.
func (c *CommandConfig) parameterDefault(name string) any {
	for i := range c.Parameters {
		if c.Parameters[i].Name == name {
			return c.Parameters[i].Default
		}
	}
	return nil
}

// documentMIMEType returns the configured content type, or the one of
// name's extension.
func (c *CommandConfig) documentMIMEType(name string) string {
	if c.Document.MimeType != "" {
		return c.Document.MimeType
	}
	ext := strings.ToLower(filepath.Ext(name))
	if t, ok := documentMIMETypes[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}
