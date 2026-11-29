using System.Text;
using Jobranger.Cli.Features.Sources;
using Jobranger.Cli.Tests.Mocks;
using static Jobranger.Cli.Tests.Mocks.FakeSiteHandler;
using static Jobranger.Cli.Tests.Mocks.SourceFixtures;

namespace Jobranger.Cli.Tests.Features.Sources;

public sealed class TeamtailorSourceTests {
    private const string firstId = "teamtailor:example:100";

    private static readonly TeamtailorSource source = new(TeamtailorFeed);
    private static readonly string feedXml = SourceTestData("teamtailor_jobs.xml");

    [Fact]
    public async Task ShouldMapListingFields_WhenItemIsInNorway() {
        FakeSiteHandler handler = Feed(feedXml);

        SourceBatch batch = await source.FetchAsync(Context(handler), CancellationToken.None);

        Assert.Equal(new SourceListing {
            Id = firstId,
            Source = "teamtailor:example",
            SourceId = "100",
            Title = "Graduate Developer",
            Company = "Example AS",
            Location = "Oslo",
            Published = "2026-08-24T06:15:00+00:00",
            Url = "https://careers.example.test/jobs/100-graduate-developer",
            Description = "Build Java services.",
        }, Assert.Single(batch.Listings));
        Assert.Equal(new HashSet<string> { firstId }, batch.ListedIds?.ToHashSet());
    }

    [Theory]
    [InlineData("<rss><broken>")]
    [InlineData("<feed><channel/></feed>")]
    [InlineData("<rss version=\"2.0\"/>")]
    [InlineData("<!DOCTYPE rss [<!ENTITY company \"Example\">]><rss><channel><title>&company;</title></channel></rss>")]
    [InlineData("<!DOCTYPE rss [<!ENTITY x SYSTEM \"file:///etc/passwd\">]><rss><channel><title>&x;</title></channel></rss>")]
    [InlineData("<!DOCTYPE rss [<!ENTITY l0 \"ha\"><!ENTITY l1 \"&l0;&l0;&l0;&l0;&l0;&l0;&l0;&l0;\">"
        + "<!ENTITY l2 \"&l1;&l1;&l1;&l1;&l1;&l1;&l1;&l1;\">]><rss><channel><title>&l2;</title></channel></rss>")]
    public async Task ShouldFailWithoutPartial_WhenFeedIsNotRss(string body) {
        FakeSiteHandler handler = Feed(body);

        SourceException error = await Assert.ThrowsAsync<SourceException>(
            () => source.FetchAsync(Context(handler), CancellationToken.None));

        Assert.Equal(("teamtailor:example failed", null), (error.Message, error.Partial));
    }

    private static FakeSiteHandler Feed(string xml) => new(_ => Body(Encoding.UTF8.GetBytes(xml)));
}
