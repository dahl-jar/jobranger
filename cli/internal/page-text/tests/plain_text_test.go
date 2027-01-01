package pagetexttests

import (
	"testing"

	pagetext "github.com/dahl-jar/jobranger/cli/internal/page-text"
)

func TestShouldReadPageText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, input, want string }{
		{"should keep words apart", "Go<b>lang</b><i>jobs</i>in<span></span>Oslo", "Go lang jobs in Oslo"},
		{"should keep punctuation close", "(<B>x</B>.<strong>y</strong>,<i>z</i>;<em>a</em>:<u>b</u>!<a href='x'>c</a>?<span>d</span>)", "(x. y, z; a: b! c? d)"},
		{"should keep nested punctuation close", "&#40;<b><i>x</i></b>&#46;", "(x."},
		{"should preserve block gaps", "x<b><br></b>. y<abbr>! z</b>&nbsp;?", "x . y ! z ?"},
		{"should keep incomplete tags", "a<>b<p>c<d", "a<>b c<d"},
		{"should stop at the first closing angle", "a<x q='>'>b<script>c</script>", "a '>b c"},
		{"should fold page spaces", "\n a&nbsp;\tb  \r\n", "a b"},
		{"should decode references once", "R&amp;D &lt;p&gt; &amp;amp; &#229;", "R&D <p> &amp; å"},
		{"should keep empty angles after a tag", "<b>x</b><>y", "x <>y"},
		{"should keep a break after a parenthesis", "(<br>x", "( x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := pagetext.PlainText(tc.input)

			if got != tc.want {
				t.Errorf("PlainText(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
