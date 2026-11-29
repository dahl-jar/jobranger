using System.Text.Json.Nodes;
using Jobranger.Cli.Features.Digest;
using Jobranger.Cli.Tests.Mocks;
using DigestEntry = Jobranger.Cli.Features.Digest.Digest;

namespace Jobranger.Cli.Tests.Features.Digest;

public sealed class DigestRenderTests {
    private const string goldenFolder = "Digest";
    private const int cardsAtLimit = 36;

    private static readonly DigestData data = DigestFixtures.Data;

    public static TheoryData<string> Cases() => [.. DigestCases.Names()];

    [Theory]
    [MemberData(nameof(Cases))]
    public void ShouldEqualGolden_WhenRenderingDigestCase(string name) {
        (DigestData caseData, string? siteUrl) = DigestCases.Load(name);
        JsonObject expected = JsonNode.Parse(MatchingFixtures.GoldenText(goldenFolder, "subjects.json"))![name]!.AsObject();

        RenderedDigest rendered = DigestEntry.Render(caseData, siteUrl, DigestFixtures.English);

        Assert.Equal(MatchingFixtures.GoldenText(goldenFolder, $"{name}.html"), rendered.Html);
        Assert.Equal(MatchingFixtures.GoldenText(goldenFolder, $"{name}.txt"), rendered.Text);
        Assert.Equal(expected["subject"]!.GetValue<string>(), rendered.Subject);
        Assert.Equal(expected["ad_ids"]!.AsArray().Select(id => id!.GetValue<string>()), rendered.AdIds);
    }

    [Theory]
    [InlineData(352, cardsAtLimit)]
    [InlineData(353, cardsAtLimit - 1)]
    public void ShouldKeepLastCard_WhenDigestIsAtSizeLimit(int twoByteLetters, int kept) {
        string fullSummary = new('a', CardText.SummaryLimit);
        string paddedSummary = new string('\u00E9', twoByteLetters) + fullSummary[twoByteLetters..];
        DigestCard[] cards = [
            .. Enumerable.Range(1, cardsAtLimit).Select(index => DigestFixtures.Card with {
                Id = $"finn:{index}",
                Summary = index == cardsAtLimit ? paddedSummary : fullSummary,
            }),
        ];

        RenderedDigest rendered = DigestEntry.Render(data with { NewToday = cards }, null, DigestFixtures.English);

        Assert.Equal(kept, rendered.AdIds.Count);
    }
}
