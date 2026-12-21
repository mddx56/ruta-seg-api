package utils

// NonNil devuelve un slice vacío en lugar de nil para que el JSON salga como [] y no como null.
func NonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
