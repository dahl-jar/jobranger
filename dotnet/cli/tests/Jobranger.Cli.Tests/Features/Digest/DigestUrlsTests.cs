using Jobranger.Cli.Features.Digest;

namespace Jobranger.Cli.Tests.Features.Digest;

public sealed class DigestUrlsTests {
    private const string adBase = "https://ads.example.test/";
    private const int quotedLetters = 400;
    private const int urlLimit = 2048;

    public static TheoryData<string> BrokenUrls() => [
        "ftp://ads.example.test/x",
        "https://",
        "https://user@ads.example.test/x",
        "https://ads.exa\u200Bmple.test/x",
        "https://[evil/x",
        "https://[1.2.3.4]/x",
        "https://[::1/x",
        "https://a]b[c/x",
        "https://[::1]@[/x",
        "https://:80/x",
        "https://ads\uFF0Fexample.test/x",
        adBase + "x" + new string(' ', urlLimit),
        adBase + new string('\u00E9', quotedLetters),
    ];

    [Theory]
    [MemberData(nameof(BrokenUrls))]
    public void ShouldRejectUrl_WhenUrlBreaksWebRule(string url) {
        WebUrl? web = DigestUrls.Web(url);

        Assert.Null(web);
    }

}
