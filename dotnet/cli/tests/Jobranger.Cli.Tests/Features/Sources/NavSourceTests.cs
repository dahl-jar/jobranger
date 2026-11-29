using System.Net;
using System.Text.Json.Nodes;
using Jobranger.Cli.Features.Sources;
using Jobranger.Cli.Tests.Mocks;
using static Jobranger.Cli.Tests.Mocks.FakeSiteHandler;
using static Jobranger.Cli.Tests.Mocks.SourceFixtures;

namespace Jobranger.Cli.Tests.Features.Sources;

public sealed class NavSourceTests {
    private const string positionKey = "nav_position";
    private const string tokenPath = "/api/publicToken";
    private const string entryPath = "/api/v1/feedentry/";
    private const string firstPage = "/api/v1/feed/1";
    private const string secondPage = "/api/v1/feed/2";
    private const string lastPageUrl = NavBase + "/api/v1/feed?last=true";
    private const string otherHost = "evil.example.test";
    private const long hostileBodyBytes = 11L * 1024 * 1024;

    private static readonly NavSource source = new();

    [Theory]
    [InlineData("occupationCategories", """[{"level1": "IT", "level2": "Utvikling"}]""", true)]
    [InlineData("title", "\"Systemutvikler\"", true)]
    [InlineData("jobtitle", "\"Systemutvikler\"", true)]
    [InlineData("categoryList", """[{"categoryType": "STYRK08", "code": "2512"}]""", true)]
    [InlineData("title", "\"Barne- og ungdomsarbeider\"", false)]
    [InlineData("occupationCategories", """[{"level1": "IT", "level2": "Drift"}]""", false)]
    [InlineData("occupationCategories", "\"IT\"", false)]
    [InlineData("categoryList", """[{"categoryType": "STYRK08", "code": "2521"}]""", false)]
    [InlineData("categoryList", """[{"categoryType": "JANZZ", "code": "2512"}]""", false)]
    [InlineData("categoryList", "\"2512\"", false)]
    public async Task ShouldKeepAd_WhenDeveloperSignalMatches(string key, string value, bool kept) {
        FakeSiteHandler handler = Site(_ => Page([FeedItem(NavUuid)]), NavEntry((key, JsonNode.Parse(value))));

        SourceBatch batch = await source.FetchAsync(Context(handler, plan: BasePlan), CancellationToken.None);

        Assert.Equal(kept ? [NavId] : [], batch.Listings.Select(listing => listing.Id));
    }

    [Fact]
    public async Task ShouldMapEntryFields_WhenEntryIsDeveloperWork() {
        FakeSiteHandler handler = Site(_ => Page([FeedItem(NavUuid)]), DeveloperEntry());

        SourceBatch batch = await source.FetchAsync(Context(handler), CancellationToken.None);

        SourceListing listing = Assert.Single(batch.Listings);
        Assert.Equal(new SourceListing {
            Id = NavId,
            Source = "nav",
            SourceId = NavUuid,
            Title = "Utvikler",
            Company = "Org One kommune",
            Location = "BERGEN",
            Published = "2026-08-24T00:00:00+02:00",
            Deadline = "2026-09-07T00:00:00+02:00",
            Url = "https://arbeidsplassen.nav.no/stillinger/stilling/00000000-0000-4000-8000-000000000001",
            ApplyUrl = "https://jobs.example.com/apply/1001?channel=NavRest&iso=no",
        }, listing with { Description = null });
        Assert.StartsWith("Vil du jobbe med barn og unge? Teamet bygger", listing.Description, StringComparison.Ordinal);
    }

    [Fact]
    public async Task ShouldRecordActiveFlags_WhenEntriesAreActiveOrInactive() {
        FakeSiteHandler handler = Site(_ => Page([FeedItem(NavUuid, "INACTIVE"), FeedItem(SecondNavUuid)]), DeveloperEntry());

        SourceBatch batch = await source.FetchAsync(
            Context(handler, known: new HashSet<string> { SecondNavId }), CancellationToken.None);

        Assert.Equal(
            new Dictionary<string, bool> { [NavId] = false, [SecondNavId] = true },
            batch.Active);
    }

    [Fact]
    public async Task ShouldStoreAbsoluteFeedUrl_WhenPageNamesRelativeOne() {
        FakeSiteHandler handler = Site(_ => Page([FeedItem(NavUuid)], feedUrl: firstPage), DeveloperEntry());

        SourceBatch batch = await source.FetchAsync(Context(handler), CancellationToken.None);

        Assert.Equal(NavBase + firstPage, batch.Cursors[positionKey]);
    }

    [Fact]
    public async Task ShouldStartAtStoredCursor_WhenCursorIsRelative() {
        FakeSiteHandler handler = Site(_ => Page([]), DeveloperEntry());
        Dictionary<string, string> cursors = new() { [positionKey] = "/api/v1/feed/stored" };

        await source.FetchAsync(Context(handler, cursors: cursors), CancellationToken.None);

        Assert.Equal([new Uri(NavBase + "/api/v1/feed/stored")], FeedUrls(handler));
    }

    [Fact]
    public async Task ShouldStartAtLastPage_WhenStoredCursorIsOnOtherHost() {
        FakeSiteHandler handler = Site(_ => Page([]), DeveloperEntry());
        Dictionary<string, string> cursors = new() { [positionKey] = $"https://{otherHost}/api/v1/feed/1" };

        await source.FetchAsync(Context(handler, cursors: cursors), CancellationToken.None);

        Assert.Equal([new Uri(lastPageUrl)], FeedUrls(handler));
    }

    [Fact]
    public async Task ShouldFollowNextUrl_WhenPageNamesOne() {
        FakeSiteHandler handler = Site(
            url => url.AbsolutePath == secondPage ? Page([]) : Page([], nextUrl: secondPage), DeveloperEntry());

        await source.FetchAsync(Context(handler), CancellationToken.None);

        Assert.Equal([new Uri(lastPageUrl), new Uri(NavBase + secondPage)], FeedUrls(handler));
    }

    [Fact]
    public async Task ShouldSendBearerToken_WhenReadingFeedAndEntries() {
        FakeSiteHandler handler = Site(_ => Page([FeedItem(NavUuid)]), DeveloperEntry());

        await source.FetchAsync(Context(handler), CancellationToken.None);

        Assert.Equal(["Bearer " + NavToken, "Bearer " + NavToken], handler.Authorizations.Skip(1));
    }

    [Theory]
    [InlineData("html")]
    [InlineData("list")]
    [InlineData("items object")]
    [InlineData("huge body")]
    [InlineData("lone surrogate next url")]
    [InlineData("number next url")]
    public async Task ShouldKeepPartialBatch_WhenNavPageIsMalformed(string hostile) {
        FakeSiteHandler handler = Site(
            url => url.AbsolutePath == secondPage
                ? HostilePage(hostile)
                : Page([FeedItem(NavUuid)], feedUrl: firstPage, nextUrl: secondPage),
            DeveloperEntry());

        SourceException error = await Assert.ThrowsAsync<SourceException>(
            () => source.FetchAsync(Context(handler), CancellationToken.None));

        FakeSiteHandler firstFails = Site(_ => Status(HttpStatusCode.NotFound), DeveloperEntry());
        string stored = NavBase + "/api/v1/feed/stored";
        Dictionary<string, string> cursors = new() { [positionKey] = stored };
        SourceException failedFirst = await Assert.ThrowsAsync<SourceException>(
            () => source.FetchAsync(Context(firstFails, cursors: cursors), CancellationToken.None));

        Assert.Equal(
            (NavId, NavBase + firstPage, stored),
            (Ids(error.Partial!.Listings), error.Partial.Cursors[positionKey], failedFirst.Partial?.Cursors[positionKey]));
    }

    [Fact]
    public async Task ShouldNotSendToken_WhenNextUrlIsOnOtherHost() {
        FakeSiteHandler handler = Site(
            _ => Page([], feedUrl: firstPage, nextUrl: $"https://{otherHost}{secondPage}"), DeveloperEntry());

        await Assert.ThrowsAsync<SourceException>(() => source.FetchAsync(Context(handler), CancellationToken.None));

        Assert.DoesNotContain(handler.Urls, url => url.Host == otherHost);
    }

    [Fact]
    public async Task ShouldKeepCursorOnApiHost_WhenFeedUrlIsOnOtherHost() {
        FakeSiteHandler handler = Site(_ => Page([FeedItem(NavUuid)], feedUrl: $"https://{otherHost}{firstPage}"),
            DeveloperEntry());

        SourceException error = await Assert.ThrowsAsync<SourceException>(
            () => source.FetchAsync(Context(handler), CancellationToken.None));

        Assert.Empty(error.Partial!.Cursors);
    }

    private static JsonObject DeveloperEntry() => NavEntry(("title", "Utvikler"));

    private static HttpResponseMessage Page(JsonArray items, string? feedUrl = null, string? nextUrl = null) =>
        Body(FeedPage(items, feedUrl, nextUrl));

    private static FakeSiteHandler Site(Func<Uri, HttpResponseMessage> feed, JsonObject entry) =>
        new(url => url.AbsolutePath == tokenPath ? Body($$"""{"publicToken": "{{NavToken}}"}""")
            : url.AbsolutePath.StartsWith(entryPath, StringComparison.Ordinal) ? Body(entry.ToJsonString())
            : feed(url));

    private static List<Uri> FeedUrls(FakeSiteHandler handler) =>
        [.. handler.Urls.Where(url => url.AbsolutePath.StartsWith("/api/v1/feed", StringComparison.Ordinal)
            && !url.AbsolutePath.StartsWith(entryPath, StringComparison.Ordinal))];

    private static HttpResponseMessage HostilePage(string hostile) => hostile switch {
        "html" => Body("<html><body>Vedlikehold</body></html>"),
        "list" => Body("[]"),
        "items object" => Body("""{"items": {}}"""),
        "lone surrogate next url" => Body("""{"items": [], "next_url": "\ud800"}"""),
        "number next url" => Body("""{"items": [], "next_url": 5}"""),
        _ => Body(new byte[hostileBodyBytes]),
    };
}
