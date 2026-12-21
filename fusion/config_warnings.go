/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"fmt"
	"sort"
	"strings"

	"go.bison9.com/mcpfusion/global"
)

// ConfigWarning is a problem with one parameter, found while loading a
// configuration file, that did not stop the load: validation keys written
// beside "validation" instead of inside it, where they are ignored, or a
// default that is not one of the parameter's enum values.
type ConfigWarning struct {
	// File is the configuration file's path, as it was given to the loader.
	File string
	// Service is the service key, for an endpoint tool; empty otherwise.
	Service string
	// CommandGroup is the command group key, for a command tool; empty
	// otherwise.
	CommandGroup string
	// Tool is the tool's name, e.g. "trello_create_label".
	Tool string
	// Parameter is the parameter's name.
	Parameter string
	// Keys are the keys the warning is about: the misplaced keys (e.g.
	// ["enum"]), or ["default"].
	Keys []string
	// Message says what is wrong and what to do, without the location.
	Message string
}

// String returns the warning as one line, naming the file, the service or
// command group, the tool and the parameter, then the message.
func (w ConfigWarning) String() string {
	owner := "service " + w.Service
	if w.CommandGroup != "" {
		owner = "command group " + w.CommandGroup
	}
	return fmt.Sprintf("%s: %s, tool %s, parameter %s: %s", w.File, owner, w.Tool, w.Parameter, w.Message)
}

// misplacedMessage is the message for validation keys outside "validation".
func misplacedMessage(keys []string) string {
	quoted := make([]string, len(keys))
	for i, key := range keys {
		quoted[i] = `"` + key + `"`
	}
	verb, pronoun := "is", "it"
	if len(quoted) > 1 {
		verb, pronoun = "are", "them"
	}
	return fmt.Sprintf(`%s %s ignored outside "validation"; move %s under "validation" to enforce %s, or delete %s`,
		strings.Join(quoted, ", "), verb, pronoun, pronoun, pronoun)
}

// parameterWarnings returns the warnings for one parameter. format is how
// the tool kind turns a value into the string it uses.
func parameterWarnings(base ConfigWarning, param ParameterConfig, format func(any) string) []ConfigWarning {
	var warnings []ConfigWarning
	base.Parameter = param.Name
	if len(param.misplacedValidation) > 0 {
		w := base
		w.Keys = append([]string(nil), param.misplacedValidation...)
		w.Message = misplacedMessage(w.Keys)
		warnings = append(warnings, w)
	}
	if !param.Static && param.Default != nil && checkEnum(param, param.Default, format) != nil {
		allowed := make([]string, len(param.Validation.Enum))
		for i, entry := range param.Validation.Enum {
			allowed[i] = format(entry)
		}
		w := base
		w.Keys = []string{"default"}
		w.Message = fmt.Sprintf("default %q is not one of its enum values (%s); it is still used when a call "+
			"leaves the parameter out, but a call that passes it is refused. Add it to the enum or change the default",
			format(param.Default), strings.Join(allowed, ", "))
		warnings = append(warnings, w)
	}
	if param.Validation != nil {
		warnings = append(warnings, ruleWarnings(base, param)...)
	}
	return warnings
}

// ruleWarnings returns the warnings for validation rules the parameter's
// type or the engine cannot enforce, and for a default outside its range.
func ruleWarnings(base ConfigWarning, param ParameterConfig) []ConfigWarning {
	var warnings []ConfigWarning
	v := param.Validation
	warn := func(key, message string) {
		w := base
		w.Keys = []string{key}
		w.Message = message
		warnings = append(warnings, w)
	}

	if !isNumericType(param.Type) {
		if v.Minimum != nil {
			warn("minimum", `"minimum" applies only to number and integer parameters; it is not enforced`)
		}
		if v.Maximum != nil {
			warn("maximum", `"maximum" applies only to number and integer parameters; it is not enforced`)
		}
	} else if !param.Static && param.Default != nil {
		if n, ok := numericValue(param.Default); ok && checkRange(param, n) != nil {
			var limits []string
			if v.Minimum != nil {
				limits = append(limits, "at least "+formatNumber(*v.Minimum))
			}
			if v.Maximum != nil {
				limits = append(limits, "at most "+formatNumber(*v.Maximum))
			}
			warn("default", fmt.Sprintf("default %s is outside its range (%s); it is still used when a call "+
				"leaves the parameter out, but a call that passes it is refused. Change the default or the range",
				formatNumber(n), strings.Join(limits, ", ")))
		}
	}

	if v.Format != "" {
		if param.Type != ParameterTypeString {
			warn("format", `"format" applies only to string parameters; it is not enforced`)
		} else if _, known := valueFormats[v.Format]; !known {
			warn("format", fmt.Sprintf("unknown format %q is not enforced", v.Format))
		}
	}
	return warnings
}

// collectWarnings lists the configuration's parameter warnings (see
// ConfigWarning), in a stable order.
func (c *Config) collectWarnings(file string) []ConfigWarning {
	var warnings []ConfigWarning

	serviceNames := make([]string, 0, len(c.Services))
	for name := range c.Services {
		serviceNames = append(serviceNames, name)
	}
	sort.Strings(serviceNames)
	for _, name := range serviceNames {
		service := c.Services[name]
		if service == nil {
			continue
		}
		for _, endpoint := range service.Endpoints {
			base := ConfigWarning{File: file, Service: name, Tool: name + "_" + endpoint.ID}
			for _, param := range endpoint.Parameters {
				warnings = append(warnings, parameterWarnings(base, param, formatAny)...)
			}
		}
	}

	groupNames := make([]string, 0, len(c.Commands))
	for name := range c.Commands {
		groupNames = append(groupNames, name)
	}
	sort.Strings(groupNames)
	for _, name := range groupNames {
		group := c.Commands[name]
		if group == nil {
			continue
		}
		for _, command := range group.Commands {
			base := ConfigWarning{File: file, CommandGroup: name, Tool: name + "_" + command.ID}
			for _, param := range command.Parameters {
				warnings = append(warnings, parameterWarnings(base, param, commandValueString)...)
			}
		}
	}

	return warnings
}

// LogConfigWarnings logs a file's load warnings at WARN: one summary line,
// then one line per warning. It does nothing without a logger or warnings.
func LogConfigWarnings(logger global.Logger, file string, warnings []ConfigWarning) {
	if logger == nil || len(warnings) == 0 {
		return
	}
	logger.Warningf("Configuration %s loaded with %d warning(s)", file, len(warnings))
	for _, warning := range warnings {
		logger.Warning(warning.String())
	}
}

// ConfigWarnings returns the warnings from loading the current configuration
// (see ConfigWarning), or nil when there are none or no configuration is
// loaded. The slice is a copy.
func (f *Fusion) ConfigWarnings() []ConfigWarning {
	if f.config == nil || len(f.config.Warnings) == 0 {
		return nil
	}
	return append([]ConfigWarning(nil), f.config.Warnings...)
}
