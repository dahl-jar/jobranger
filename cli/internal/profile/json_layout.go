package profile

import jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"

const (
	rootDepth  = 1
	itemDepth  = 2
	fieldDepth = 3
)

func appendLine(target []byte, depth int) []byte {
	target = append(target, '\n')
	for range depth {
		target = append(target, ' ')
	}
	return target
}

func appendKey(target []byte, depth int, key string, first bool) []byte {
	if !first {
		target = append(target, ',')
	}
	target = jsonvalues.AppendString(appendLine(target, depth), key)
	return append(target, ':', ' ')
}

func appendItems[T any](target []byte, items []T, write func([]byte, T) []byte) []byte {
	target = append(target, '[')
	for i, item := range items {
		if i > 0 {
			target = append(target, ',')
		}
		target = write(appendLine(target, itemDepth), item)
	}
	if len(items) > 0 {
		target = appendLine(target, rootDepth)
	}
	return append(target, ']')
}
