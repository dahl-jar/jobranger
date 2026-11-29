using System.Text;
using System.Text.Json.Nodes;
using Jobranger.Cli.Features.Sources;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Testing;
using static Jobranger.Cli.Tests.Mocks.FakeSiteHandler;
using static Jobranger.Cli.Tests.Mocks.SourceFixtures;

namespace Jobranger.Cli.Tests.Features.Sources;

public sealed class AshbySourceTests {
    private static readonly AshbySource source = new(AshbyFeed);

    [Fact]
    public async Task ShouldListOnlyListedNorwegianJobs_WhenBoardHasForeignAndUnlistedJobs() {
        FakeSiteHandler handler = Board(BoardJson());
        FakeLogger logger = new();

        SourceBatch batch = await source.FetchAsync(Context(handler, logger: logger), CancellationToken.None);

        Assert.Equal(
            ("ashby:example-one:ash-1,ashby:example-one:ash-2", 2, ""),
            (Ids(batch.Listings), batch.Read, Events(logger)));
        Assert.Equal(new SourceListing {
            Id = "ashby:example-one:ash-1",
            Source = "ashby:example-one",
            SourceId = "ash-1",
            Title = "Software Engineer",
            Company = "Org One AS",
            Location = "Oslo",
            Published = "2026-08-20T10:00:00.000Z",
            Url = "https://jobs.ashbyhq.com/example-one/ash-1",
            Description = "Build Python services.",
        }, batch.Listings[0]);
        Assert.Equal(
            new HashSet<string> { "ashby:example-one:ash-1", "ashby:example-one:ash-2" },
            batch.ListedIds?.ToHashSet());
        Assert.Equal("Bergen", batch.Listings[1].Location);
    }

    [Theory]
    [InlineData("{}")]
    [InlineData("""{"jobs": {}}""")]
    [InlineData("[]")]
    public async Task ShouldFailWithoutPartial_WhenBoardEnvelopeIsBroken(string body) {
        FakeSiteHandler handler = new(_ => Body(body));

        SourceException error = await Assert.ThrowsAsync<SourceException>(
            () => source.FetchAsync(Context(handler), CancellationToken.None));

        Assert.Equal(("ashby:example-one failed", null), (error.Message, error.Partial));
    }

    private static JsonObject BoardJson() => JsonNode.Parse(SourceTestData("ashby_board.json"))!.AsObject();

    private static FakeSiteHandler Board(JsonObject board) =>
        new(_ => Body(Encoding.UTF8.GetBytes(board.ToJsonString())));
}
