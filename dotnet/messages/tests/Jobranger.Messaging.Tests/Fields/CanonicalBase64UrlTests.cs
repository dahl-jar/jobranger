using Jobranger.Messaging.Fields;

namespace Jobranger.Messaging.Tests.Fields;

public sealed class CanonicalBase64UrlTests {
    private const int keyBytes = 32;

    [Theory]
    [InlineData(null)]
    [InlineData("11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHUR")]
    [InlineData("11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURoA")]
    [InlineData("11qYAYKxCrfVS+7TyWQHOg7hcvPapiMlrwIaaPcHURo")]
    [InlineData("11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURp")]
    public void ShouldRejectTextThatIsNotCanonicalForLength(string? text) {
        bool decoded = CanonicalBase64Url.TryDecode(text, keyBytes, out _);

        Assert.False(decoded);
    }
}
