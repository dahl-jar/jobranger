using Jobranger.Cli.Storage;

namespace Jobranger.Cli.Tests.Storage;

public sealed class JsonListsTests {
    [Theory]
    [InlineData(new[] { "C\"#", "back\\slash" }, "[\"C\\\"#\", \"back\\\\slash\"]")]
    [InlineData(new[] { "line\nbreak\ttab\u0001" }, "[\"line\\nbreak\\ttab\\u0001\"]")]
    public void ShouldWritePythonJson_WhenListIsStored(string[] items, string expected) {
        Assert.Equal(expected, JsonLists.Write(items));
    }
}
