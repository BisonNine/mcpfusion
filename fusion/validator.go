/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.bison9.com/mcpfusion/global"
)

// Validator handles parameter validation
type Validator struct {
	logger global.Logger
}

// NewValidator creates a new Validator
func NewValidator(opts ...ComponentOption) *Validator {
	logger := newComponentOptions(opts).logger
	return &Validator{
		logger: logger,
	}
}

// ValidateParameters validates input parameters against their definitions
// It may modify the args map to auto-convert compatible date formats
func (v *Validator) ValidateParameters(params []ParameterConfig, args map[string]any) error {
	if v.logger != nil {
		v.logger.Debugf("Validating %d parameters", len(params))
	}

	for _, param := range params {
		value, exists := lookupArg(args, param.Name)

		// Check required parameters
		if param.Required && !exists {
			if v.logger != nil {
				v.logger.Errorf("Required parameter missing: %s", param.Name)
			}
			return NewValidationError(param.Name, nil, "required", "parameter is required")
		}

		// Skip validation if parameter not provided and not required
		if !exists {
			// Apply default value if specified; otherwise remove any empty placeholder
			if param.Default != nil {
				args[param.Name] = param.Default
				if v.logger != nil {
					v.logger.Debugf("Applied default value for parameter %s: %v", param.Name, param.Default)
				}
			} else {
				delete(args, param.Name)
			}
			continue
		}

		// Validate parameter type
		if err := v.validateType(param, value); err != nil {
			if v.logger != nil {
				v.logger.Errorf("Type validation failed for parameter %s: %v", param.Name, err)
			}
			return err
		}

		// Apply additional validation rules
		if param.Validation != nil {
			if err := v.applyValidationRules(param, value, args, formatAny); err != nil {
				if v.logger != nil {
					v.logger.Errorf("Validation rule failed for parameter %s: %v", param.Name, err)
				}
				return err
			}
		}
	}

	if v.logger != nil {
		v.logger.Debug("Parameter validation successful")
	}

	return nil
}

// validateType validates that a value matches the expected type
func (v *Validator) validateType(param ParameterConfig, value any) error {
	switch param.Type {
	case "string":
		if _, ok := value.(string); !ok {
			return NewValidationError(param.Name, value, "type",
				"expected string type")
		}

	case "number":
		switch value := value.(type) {
		case int, int32, int64, float32, float64:
			// Valid number types
		case string:
			// Try to parse string as number
			if _, err := strconv.ParseFloat(value, 64); err != nil {
				return NewValidationError(param.Name, value, "type",
					"expected number type")
			}
		default:
			return NewValidationError(param.Name, value, "type",
				"expected number type")
		}

	case "boolean":
		switch v := value.(type) {
		case bool:
			// Valid boolean
		case string:
			// Try to parse string as boolean
			str := strings.ToLower(v)
			if str != "true" && str != "false" {
				return NewValidationError(param.Name, value, "type",
					"expected boolean type")
			}
		default:
			return NewValidationError(param.Name, value, "type",
				"expected boolean type")
		}

	case "array":
		switch value.(type) {
		case []any, []string, []int, []float64:
			// Valid array types
		default:
			return NewValidationError(param.Name, value, "type",
				"expected array type")
		}

	case "object":
		switch value.(type) {
		case map[string]any:
			// Valid object type
		default:
			return NewValidationError(param.Name, value, "type",
				"expected object type")
		}

	default:
		if v.logger != nil {
			v.logger.Warningf("Unknown parameter type: %s", param.Type)
		}
	}

	return nil
}

// formatAny is how an endpoint tool turns a value into the string it sends.
func formatAny(value any) string {
	return fmt.Sprintf("%v", value)
}

// applyValidationRules applies the parameter's validation rules (pattern,
// length and enum) to value. Endpoint and command tools both use it; format
// is how the tool kind turns a value into the string it uses, for the enum
// comparison. It may modify the args map to auto-convert compatible date
// formats.
func (v *Validator) applyValidationRules(param ParameterConfig, value any, args map[string]any, format func(any) string) error {
	validation := param.Validation

	// Format validation for strings, on the value as the caller sent it
	// (before any conversion below).
	if err := checkFormat(param, value); err != nil {
		return err
	}

	// Pattern validation for strings
	if validation.Pattern != "" {
		str, ok := value.(string)
		if !ok {
			return nil // Pattern only applies to strings
		}

		pattern, err := regexp.Compile(validation.Pattern)
		if err != nil {
			return NewValidationError(param.Name, validation.Pattern, "pattern",
				"invalid validation pattern")
		}

		if !pattern.MatchString(str) {
			// Check if this is a YYYYMMDD pattern and try ISO date conversion
			if validation.Pattern == "^\\d{8}$" {
				convertedDate := v.tryConvertISOToYYYYMMDD(str)
				if convertedDate != "" {
					// Successfully converted, update the args map
					args[param.Name] = convertedDate
					if v.logger != nil {
						v.logger.Debugf("Auto-converted ISO date '%s' to YYYYMMDD '%s' for parameter %s", str, convertedDate, param.Name)
					}
					return nil
				}
			}
			return NewValidationError(param.Name, str, "pattern",
				fmt.Sprintf("value does not match pattern: %s", validation.Pattern))
		}
	}

	// Length validation for strings
	if str, ok := value.(string); ok {
		if validation.MinLength != nil && *validation.MinLength > 0 && len(str) < *validation.MinLength {
			return NewValidationError(param.Name, str, "minLength",
				fmt.Sprintf("value length %d is less than minimum %d", len(str), *validation.MinLength))
		}

		if validation.MaxLength != nil && *validation.MaxLength > 0 && len(str) > *validation.MaxLength {
			return NewValidationError(param.Name, str, "maxLength",
				fmt.Sprintf("value length %d exceeds maximum %d", len(str), *validation.MaxLength))
		}
	}

	// Enum validation
	if err := checkEnum(param, value, format); err != nil {
		return err
	}

	// Numeric range validation
	if err := checkRange(param, value); err != nil {
		return err
	}

	return nil
}

// isNumericType reports whether a parameter type takes numbers, so a
// minimum or maximum applies to it.
func isNumericType(t ParameterType) bool {
	return t == ParameterTypeNumber || t == ParameterTypeInteger
}

// numericValue returns value as a number: a Go number, or a string that
// parses as one, as the engine accepts for a number parameter.
func numericValue(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n, err == nil
	default:
		return 0, false
	}
}

// formatNumber writes a limit or value without a trailing ".0".
func formatNumber(n float64) string {
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// checkRange applies the parameter's inclusive minimum and maximum to a
// number or integer parameter's value. A value that is not a number is
// left to the type check, as before.
func checkRange(param ParameterConfig, value any) error {
	v := param.Validation
	if v == nil || (v.Minimum == nil && v.Maximum == nil) || !isNumericType(param.Type) {
		return nil
	}
	n, ok := numericValue(value)
	if !ok {
		return nil
	}
	if v.Minimum != nil && n < *v.Minimum {
		return NewValidationError(param.Name, formatNumber(n), "minimum",
			fmt.Sprintf("must be at least %s", formatNumber(*v.Minimum)))
	}
	if v.Maximum != nil && n > *v.Maximum {
		return NewValidationError(param.Name, formatNumber(n), "maximum",
			fmt.Sprintf("must be at most %s", formatNumber(*v.Maximum)))
	}
	return nil
}

// checkFormat applies the parameter's format to a string parameter's string
// value. A format the engine does not know is a hint only.
func checkFormat(param ParameterConfig, value any) error {
	if param.Validation == nil || param.Validation.Format == "" || param.Type != ParameterTypeString {
		return nil
	}
	format, known := valueFormats[param.Validation.Format]
	if !known {
		return nil
	}
	str, ok := value.(string)
	if !ok || format.valid(str) {
		return nil
	}
	return NewValidationError(param.Name, str, "format", "value must be "+format.expected)
}

// checkEnum returns a validation error when param declares an enum and value
// is not one of its entries. Both sides are compared, case-sensitively, as the
// strings format gives, so the caller decides the coercion: the one its tool
// kind applies before using the value.
func checkEnum(param ParameterConfig, value any, format func(any) string) error {
	if param.Validation == nil || len(param.Validation.Enum) == 0 {
		return nil
	}

	given := format(value)
	allowed := make([]string, len(param.Validation.Enum))
	for i, entry := range param.Validation.Enum {
		allowed[i] = format(entry)
		if given == allowed[i] {
			return nil
		}
	}

	return NewValidationError(param.Name, given, "enum",
		fmt.Sprintf("value must be one of: %s", strings.Join(allowed, ", ")))
}

// tryConvertISOToYYYYMMDD attempts to convert an ISO date string to YYYYMMDD format
// Returns the converted date string if successful, empty string if conversion fails
func (v *Validator) tryConvertISOToYYYYMMDD(isoDate string) string {
	// Try parsing common ISO date formats
	formats := []string{
		"2006-01-02T15:04:05Z",          // RFC3339 with Z
		"2006-01-02T15:04:05.000Z",      // RFC3339 with milliseconds and Z
		"2006-01-02T15:04:05-07:00",     // RFC3339 with timezone
		"2006-01-02T15:04:05.000-07:00", // RFC3339 with milliseconds and timezone
		"2006-01-02",                    // Date only
	}

	for _, format := range formats {
		if t, err := time.Parse(format, isoDate); err == nil {
			// Successfully parsed, convert to YYYYMMDD
			return t.Format("20060102")
		}
	}

	// No successful conversion
	return ""
}

// ValidateEndpoint validates an endpoint configuration
func (v *Validator) ValidateEndpoint(endpoint EndpointConfig) error {
	if endpoint.ID == "" {
		return NewConfigurationError("endpoint.id", "", "endpoint ID is required", nil)
	}

	if endpoint.Name == "" {
		return NewConfigurationError("endpoint.name", "", "endpoint name is required", nil)
	}

	if endpoint.Method == "" {
		return NewConfigurationError("endpoint.method", "", "endpoint method is required", nil)
	}

	// Validate HTTP method
	validMethods := map[string]bool{
		"GET":     true,
		"POST":    true,
		"PUT":     true,
		"DELETE":  true,
		"PATCH":   true,
		"HEAD":    true,
		"OPTIONS": true,
	}

	if !validMethods[endpoint.Method] {
		return NewConfigurationError("endpoint.method", endpoint.Method,
			"invalid HTTP method", nil)
	}

	if endpoint.Path == "" {
		return NewConfigurationError("endpoint.path", "", "endpoint path is required", nil)
	}

	// Validate parameters
	for i, param := range endpoint.Parameters {
		if err := v.validateParameterConfig(param); err != nil {
			return NewConfigurationError(fmt.Sprintf("endpoint.parameters[%d]", i), "",
				err.Error(), nil)
		}
	}

	// Validate response configuration
	if endpoint.Response.Type != "" {
		validTypes := map[string]bool{
			"json":   true,
			"text":   true,
			"binary": true,
		}

		if !validTypes[string(endpoint.Response.Type)] {
			return NewConfigurationError("endpoint.response.type", string(endpoint.Response.Type),
				"invalid response type", nil)
		}
	}

	return nil
}

// validateParameterConfig validates a parameter configuration
func (v *Validator) validateParameterConfig(param ParameterConfig) error {
	if param.Name == "" {
		return fmt.Errorf("parameter name is required")
	}

	if param.Type == "" {
		return fmt.Errorf("parameter type is required for %s", param.Name)
	}

	validTypes := map[string]bool{
		"string":  true,
		"number":  true,
		"integer": true,
		"boolean": true,
		"array":   true,
		"object":  true,
	}

	if !validTypes[string(param.Type)] {
		return fmt.Errorf("invalid parameter type for %s: %s", param.Name, param.Type)
	}

	if param.Location == "" {
		return fmt.Errorf("parameter location is required for %s", param.Name)
	}

	validLocations := map[string]bool{
		"path":     true,
		"query":    true,
		"body":     true,
		"header":   true,
		"file":     true,
		"filepath": true,
	}

	if !validLocations[string(param.Location)] {
		return fmt.Errorf("invalid parameter location for %s: %s", param.Name, param.Location)
	}

	// Validate transformation if present
	if param.Transform != nil {
		if param.Transform.TargetName == "" {
			return fmt.Errorf("transform target name is required for %s", param.Name)
		}
		if param.Transform.Expression == "" {
			return fmt.Errorf("transform expression is required for %s", param.Name)
		}
	}

	return nil
}
