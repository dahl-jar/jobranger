using Jobranger.Cli.Http;

namespace Jobranger.Cli.Tests.Http;

public sealed class OllamaUrlsTests {
    private const string ollamaUrl = "http://box:11434";

    [Theory]
    [InlineData("http://user:p@ss@box:11434", ollamaUrl)]
    [InlineData("http://user:Qa/Secret#Pw42@box:11434", ollamaUrl)]
    [InlineData("http:/user:Secret@box:11434", "http:/box:11434")]
    [InlineData(ollamaUrl, ollamaUrl)]
    [InlineData("user_name:Secret42@box:11434", "box:11434")]
    public void ShouldHideUserinfo_WhenShowingUrl(string url, string shown) {
        Assert.Equal(shown, OllamaUrls.WithoutUserinfo(url));
    }

    [Theory]
    [InlineData("http://user:Secret42@[::1", "ollama_url 'http://[::1' is not an http or https URL with a host")]
    [InlineData("ftp://box:11434", "ollama_url 'ftp://box:11434' is not an http or https URL with a host")]
    public void ShouldThrowConnectionError_WhenUrlIsNotHttp(string url, string message) {
        ApiException error = Assert.Throws<ApiException>(() => OllamaUrls.CheckedRoot(url));

        Assert.Equal((ApiErrorKind.Connection, message), (error.Kind, error.Message));
    }
}
