package httpapi

import (
	"reflect"
	"strings"
)

// jsonName makes validation messages use the API's field names.
func jsonName(f reflect.StructField) string {
	for _, tag := range []string{"json", "form"} {
		if n, _, _ := strings.Cut(f.Tag.Get(tag), ","); n != "" && n != "-" {
			return n
		}
	}
	return f.Name
}
