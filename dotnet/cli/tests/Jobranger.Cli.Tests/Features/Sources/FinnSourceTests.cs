using System.Net;
using System.Text.Json.Nodes;
using System.Web;
using Jobranger.Cli.Catalogue;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Sources;
using Jobranger.Cli.Tests.Mocks;
using static Jobranger.Cli.Tests.Mocks.FakeSiteHandler;
using static Jobranger.Cli.Tests.Mocks.SourceFixtures;
using CatalogueEntry = Jobranger.Cli.Catalogue.Catalogue;

namespace Jobranger.Cli.Tests.Features.Sources;

public sealed class FinnSourceTests {
    private const string recentKey = "finn_recent_since";
    private const string since = "2026-10-06T00:00:00+00:00";
    private const string applyUrl = "https://jobs.example.test/apply/1";
    private const string searchPath = "/job/search";
    private const string adPath = "/job/ad/";
    private const int categoryPageCap = 20;

    private static readonly FinnSource source = new();

    private static readonly string adPage = SourceTestData("finn_ad_imported.html")
        + $"<script>\\\"applicationUrl\\\",\\\"{applyUrl}\\\"</script>";

    [Fact]
    public async Task ShouldMarkScanIncomplete_WhenCategoryPageCapIsReached() {
        FakeSiteHandler lastPage = Site([], [.. Enumerable.Range(1, 50).Select(id => SearchDoc(id))], categoryMatches: 500);
        FakeSiteHandler matchCount = Site([], [SearchDoc(2)], categoryMatches: 50, categoryLast: 5);
        FakeSiteHandler capped = Site([], [SearchDoc(2)], categoryMatches: 10_000, categoryLast: 999);

        await source.FetchAsync(Context(lastPage), CancellationToken.None);
        SourceBatch matched = await source.FetchAsync(Context(matchCount), CancellationToken.None);
        SourceBatch cappedBatch = await source.FetchAsync(Context(capped), CancellationToken.None);

        Assert.Equal(
            (1, 1, true, categoryPageCap, false),
            (CategoryRequests(lastPage).Count, CategoryRequests(matchCount).Count, matched.FinnSync!.Complete,
                CategoryRequests(capped).Count, cappedBatch.FinnSync!.Complete));
    }

    [Fact]
    public async Task ShouldMatchJobTitle_WhenScanningRecentAds() {
        JsonObject[] docs = [
            SearchDoc(1, ("heading", "Er du klar for å bytte rede?"), ("job_title", "Data"), ("published", NewMs)),
            RecentDeveloperDoc(2, ("job_title", "Selger")),
            RecentDeveloperDoc(3),
            RecentDeveloperDoc(4, ("heading", "Senior backend-utvikler")),
        ];
        FakeSiteHandler handler = Site(docs, [SearchDoc(9)]);

        SourceBatch batch = await source.FetchAsync(
            Context(handler, known: new HashSet<string> { "finn:3", "finn:9" }), CancellationToken.None);

        Assert.Equal(["finn:1"], batch.Listings.Select(listing => listing.Id));
    }

    [Fact]
    public async Task ShouldListJobTitles_WhenCategoryScanReadsDocs() {
        FakeSiteHandler handler = Site(
            [RecentDeveloperDoc(7, ("job_title", "Utvikler"))],
            [SearchDoc(2, ("job_title", "Utvikler")), SearchDoc(3, ("job_title", "Tester"))]);

        SourceBatch batch = await source.FetchAsync(Context(handler), CancellationToken.None);

        Assert.Equal(
            ["finn:2=Utvikler", "finn:3=Tester", "finn:7=Utvikler"],
            batch.JobTitles.Select(entry => $"{entry.Key}={entry.Value}").Order(StringComparer.Ordinal));
    }

    [Fact]
    public async Task ShouldStopRecentScan_WhenPageIsOlderThanCursor() {
        Dictionary<int, long> published = new() { [1] = NewMs, [2] = OldMs, [3] = OldMs };
        FakeSiteHandler handler = Site(
            page => [SearchDoc(page, ("published", published[page]))], [SearchDoc(9)], recentLast: 3);

        SourceBatch batch = await source.FetchAsync(Cursor(handler), CancellationToken.None);
        SourceBatch empty = await source.FetchAsync(Context(Site([], [SearchDoc(9)])), CancellationToken.None);

        Assert.Equal(
            (2, "2026-10-04T00:00:00+00:00", null),
            (RecentRequests(handler).Count, batch.FinnSync!.WindowStart, empty.FinnSync!.WindowStart));
    }

    [Fact]
    public async Task ShouldStoreRecentCursorDayBeforeRun_WhenRecentScanSucceeds() {
        FakeSiteHandler handler = Site([], [SearchDoc(2)]);

        SourceBatch batch = await source.FetchAsync(Context(handler), CancellationToken.None);

        Assert.Equal("2026-10-06T03:00:00+00:00", batch.Cursors[recentKey]);
    }

    [Fact]
    public async Task ShouldMarkRecentAdsUnlisted_WhenRecentScanFindsNewAd() {
        FakeSiteHandler handler = Site([RecentDeveloperDoc(7)], [SearchDoc(2)]);

        SourceBatch batch = await source.FetchAsync(Context(handler), CancellationToken.None);

        Assert.Equal(["finn:7"], batch.FinnSync!.UnlistedIds);
    }

    [Fact]
    public async Task ShouldKeepCategoryResults_WhenRecentScanFails() {
        FakeSiteHandler handler = Site([], [SearchDoc(2)], fail: "recent");

        SourceException error = await Assert.ThrowsAsync<SourceException>(
            () => source.FetchAsync(Context(handler), CancellationToken.None));

        Assert.Equal(
            ("finn:2", 0),
            (Ids(error.Partial!.Listings), error.Partial.Cursors.Count));
    }

    [Fact]
    public async Task ShouldFailWithIncompleteSync_WhenCategoryScanIsEmpty() {
        FakeSiteHandler handler = Site([RecentDeveloperDoc(7)], []);

        SourceException error = await Assert.ThrowsAsync<SourceException>(
            () => source.FetchAsync(Context(handler), CancellationToken.None));

        Assert.Equal((false, "finn:7"), (error.Partial!.FinnSync!.Complete, Ids(error.Partial.Pages)));
    }

    [Fact]
    public async Task ShouldKeepRecentAds_WhenCategoryScanFails() {
        FakeSiteHandler handler = Site([RecentDeveloperDoc(7)], [], fail: "category");

        SourceException error = await Assert.ThrowsAsync<SourceException>(
            () => source.FetchAsync(Context(handler), CancellationToken.None));

        Assert.Equal(
            ("finn:7", 1, "finn:7"),
            (Ids(error.Partial!.Listings), error.Partial.Read, Ids(error.Partial.Pages)));
    }

    [Fact]
    public async Task ShouldFillPage_WhenAdIsNew() {
        FakeSiteHandler handler = Site([], [SearchDoc(2)]);

        SourceBatch batch = await source.FetchAsync(Context(handler), CancellationToken.None);

        PageResult page = Assert.Single(batch.Pages);
        Assert.Equal(("finn:2", applyUrl, true), (page.ListingId, page.ApplyUrl, page.Description is not null));
    }

    [Fact]
    public async Task ShouldFetchPage_WhenTitleLevelIsTargeted() {
        FakeSiteHandler handler = Site([], [SearchDoc(2, ("heading", "Senior utvikler"))]);
        Targets targets = new() { Limits = new Limits { Levels = ["junior", "senior"] } };
        SourcePlan plan = CatalogueEntry.Load().PlanFor(targets);

        SourceBatch batch = await source.FetchAsync(Context(handler, plan: plan), CancellationToken.None);

        FakeSiteHandler skippedHandler = Site([], [SearchDoc(2, ("heading", "Senior utvikler"))]);
        SourceBatch skipped = await source.FetchAsync(Context(skippedHandler), CancellationToken.None);

        Assert.Equal(
            ((1, true), (new PageResult("finn:2", null, null, "senior"), 0)),
            ((AdRequests(handler).Count, Assert.Single(batch.Pages).Description is not null),
                (Assert.Single(skipped.Pages), AdRequests(skippedHandler).Count)));
    }

    private static FetchContext Cursor(FakeSiteHandler handler) =>
        Context(handler, cursors: new Dictionary<string, string> { [recentKey] = since });

    private static FakeSiteHandler Site(
        JsonObject[] recentDocs,
        JsonObject[] categoryDocs,
        string? fail = null,
        int recentLast = 1,
        int categoryMatches = -1,
        int categoryLast = 1) =>
        Site(_ => recentDocs, categoryDocs, fail, recentLast, categoryMatches, categoryLast);

    private static FakeSiteHandler Site(
        Func<int, JsonObject[]> recentDocs,
        JsonObject[] categoryDocs,
        string? fail = null,
        int recentLast = 1,
        int categoryMatches = -1,
        int categoryLast = 1) =>
        new(url => {
            if (url.AbsolutePath.StartsWith(adPath, StringComparison.Ordinal)) {
                return Body(adPage);
            }
            bool recent = IsRecent(url);
            if (fail == (recent ? "recent" : "category")) {
                return Status(HttpStatusCode.NotFound);
            }
            if (recent) {
                JsonObject[] docs = recentDocs(int.Parse(HttpUtility.ParseQueryString(url.Query)["page"]!));
                return Body(SearchHtml(docs, docs.Length, recentLast));
            }
            return Body(SearchHtml(categoryDocs, categoryMatches < 0 ? categoryDocs.Length : categoryMatches, categoryLast));
        });

    private static bool IsRecent(Uri url) => HttpUtility.ParseQueryString(url.Query)["sort"] is not null;

    private static List<Uri> RecentRequests(FakeSiteHandler handler) =>
        [.. handler.Urls.Where(url => url.AbsolutePath == searchPath && IsRecent(url))];

    private static List<Uri> CategoryRequests(FakeSiteHandler handler) =>
        [.. handler.Urls.Where(url => url.AbsolutePath == searchPath && !IsRecent(url))];

    private static List<Uri> AdRequests(FakeSiteHandler handler) =>
        [.. handler.Urls.Where(url => url.AbsolutePath.StartsWith(adPath, StringComparison.Ordinal))];
}
