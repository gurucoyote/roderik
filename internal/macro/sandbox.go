package macro

import (
	"fmt"

	"github.com/dop251/goja"
)

// createVM creates a sandboxed goja runtime with dangerous globals disabled.
func createVM() *goja.Runtime {
	vm := goja.New()
	vm.Set("eval", goja.Undefined())
	vm.Set("Function", goja.Undefined())
	vm.Set("setTimeout", goja.Undefined())
	vm.Set("setInterval", goja.Undefined())
	return vm
}

// exportValue converts a goja.Value to a plain Go type.
// Returns nil for undefined, null, and nil values.
func exportValue(v goja.Value) any {
	if v == nil {
		return nil
	}
	if goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	switch val := v.(type) {
	case *goja.Object:
		return exportObject(val)
	default:
		return v.Export()
	}
}

// exportObject recursively converts a goja.Object to map[string]any or []any.
func exportObject(obj *goja.Object) any {
	// Check if it's an array by seeing if it has a numeric length property
	// and is not a plain object
	lengthVal := obj.Get("length")
	if lengthVal != nil && !goja.IsUndefined(lengthVal) && !goja.IsNull(lengthVal) {
		return exportArray(obj)
	}

	result := make(map[string]any)
	keys := obj.Keys()
	for _, key := range keys {
		val := obj.Get(key)
		result[key] = exportValue(val)
	}
	return result
}

// exportArray converts a goja array object to []any.
func exportArray(obj *goja.Object) []any {
	length := obj.Get("length").ToInteger()
	result := make([]any, length)
	for i := int64(0); i < length; i++ {
		val := obj.Get(fmt.Sprintf("%d", i))
		result[i] = exportValue(val)
	}
	return result
}
