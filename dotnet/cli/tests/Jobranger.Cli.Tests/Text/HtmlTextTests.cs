using Jobranger.Cli.Text;

namespace Jobranger.Cli.Tests.Text;

public sealed class HtmlTextTests {
    [Fact]
    public void ShouldEscapeQuote_WhenTextHasDoubleQuote() {
        Assert.Equal("a&quot;b", HtmlText.Escape("a\"b"));
    }
}
