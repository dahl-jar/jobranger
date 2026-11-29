using Jobranger.Cli.Config;

namespace Jobranger.Cli.Tests.Config;

public sealed class ServiceUrlsTests {
    [Theory]
    [InlineData("ftp://relay.example.test")]
    [InlineData("relay.example.test")]
    [InlineData("http://relay.example.test")]
    [InlineData("https://user:pass-1234@relay.example.test")]
    [InlineData("https://relay.example.test/?token=pass-1234")]
    [InlineData("https://relay.example.test/#pass-1234")]
    public void ShouldRejectOverride_WhenItIsNotPlainHttpUrl(string url) {
        ConfigInvalidException invalid = Assert.Throws<ConfigInvalidException>(
            () => ServiceUrls.From(new Dictionary<string, string> { ["JOBRANGER_RELAY_URL"] = url }));

        Assert.Equal([new ConfigError("JOBRANGER_RELAY_URL", ConfigProblem.NotServiceUrl)], invalid.Errors);
    }
}
