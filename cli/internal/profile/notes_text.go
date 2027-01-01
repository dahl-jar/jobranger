package profile

import jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"

func (notes Notes) Text() (string, bool) {
	if notes.About == "" && len(notes.Documents) == 0 {
		return "", false
	}
	target := appendKey([]byte{'{'}, rootDepth, aboutKey, true)
	target = jsonvalues.AppendString(target, notes.About)
	target = appendKey(target, rootDepth, docsKey, false)
	target = appendItems(target, notes.Documents, appendDocument)
	target = appendLine(target, 0)
	return string(append(target, '}')), true
}

func appendDocument(target []byte, document Document) []byte {
	target = append(target, '{')
	target = appendKey(target, fieldDepth, idKey, true)
	target = jsonvalues.AppendString(target, document.ID)
	target = appendKey(target, fieldDepth, nameKey, false)
	target = jsonvalues.AppendString(target, document.Name)
	target = appendKey(target, fieldDepth, textKey, false)
	target = jsonvalues.AppendString(target, document.Text)
	target = appendLine(target, itemDepth)
	return append(target, '}')
}
