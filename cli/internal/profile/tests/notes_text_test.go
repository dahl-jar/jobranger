package profiletests

import (
	"strings"
	"testing"
)

func TestShouldWriteNotesText(t *testing.T) {
	t.Parallel()
	second := strings.NewReplacer("doc_a", "doc_b", "Go", `"ø\n<"`).Replace(singleDocument)
	for _, tc := range []struct{ name, input, want string }{
		{"should write notes text", "about: Student\n" + singleDocument, `{
 "about": "Student",
 "docs": [
  {
   "id": "doc_a",
   "name": "CV",
   "text": "Go"
  }
 ]
}`},
		{"should write an empty document list", "about: ' '", `{
 "about": " ",
 "docs": []
}`},
		{"should keep document order", pairedDocuments(second), `{
 "about": "",
 "docs": [
  {
   "id": "doc_a",
   "name": "CV",
   "text": "Go"
  },
  {
   "id": "doc_b",
   "name": "CV",
   "text": "ø\n<"
  }
 ]
}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			notes := loadNotes(t, tc.input)

			got, ok := notes.Text()

			if !ok || got != tc.want {
				t.Errorf("notes text = %q, %t, want %q, true", got, ok, tc.want)
			}
		})
	}
}
