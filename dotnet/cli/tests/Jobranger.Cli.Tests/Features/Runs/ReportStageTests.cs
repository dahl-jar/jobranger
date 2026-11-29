using System.Net;
using System.Runtime.Versioning;
using Jobranger.Cli.Catalogue;
using Jobranger.Cli.Features.Ads;
using Jobranger.Cli.Features.Matching;
using Jobranger.Cli.Features.Runs;
using Jobranger.Cli.Storage;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;
using static Jobranger.Cli.Tests.Mocks.AdFixtures;
using static Jobranger.Cli.Tests.Mocks.RunFixtures;
using AdsEntry = Jobranger.Cli.Features.Ads.Ads;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;

namespace Jobranger.Cli.Tests.Features.Runs;

[UnsupportedOSPlatform("windows")]
public sealed class ReportStageTests : IDisposable {
    private const string version = MatchingFixtures.Version;
    private const string finnAdId = "finn:1";
    private const string finnHeading = ".NET-utvikler til team for betalingstjenester";
    private const string jobTitle = ".NET-utvikler";
    private const string statusQuery = "SELECT apply_status, closed_reason FROM ads WHERE id = 'finn:1'";

    private static readonly IReadOnlyDictionary<string, string> jobTitles =
        new Dictionary<string, string> { [finnAdId] = jobTitle };

    private static readonly string[] checkedIds = ["finn:1", "finn:2", "finn:3", "finn:4", "finn:5", "finn:7"];

    private readonly TestDatabase db = new();
    private readonly AdsEntry ads;
    private readonly AdStore store;

    public ReportStageTests() {
        ads = new AdsEntry(db.Connection, Clock());
        store = new AdStore(db.Connection, Clock());
    }

    public void Dispose() => db.Dispose();

    [Theory]
    [InlineData(finnHeading, "Kotlin-utvikler", false, false, "expired|filled")]
    [InlineData(finnHeading, "Kotlin-utvikler", true, false, "active|NULL")]
    [InlineData(finnHeading, jobTitle, false, false, "NULL|NULL")]
    [InlineData("Kotlin-utvikler", "Kotlin-utvikler", false, true, "NULL|NULL")]
    public async Task ShouldExpireFinnAd_WhenFeedMissesJobTitle(
        string heading, string feedTitle, bool applyLinkActive, bool groupedDuplicate, string expected) {
        Ad finnAd = Pending(1, heading, "Example Tech AS") with { ApplyUrl = applyLinkActive ? ApplyUrl : null };
        if (groupedDuplicate) {
            ads.Upsert(finnAd);
            ads.Upsert(Pending(9, feedTitle, "Example Tech") with { Id = "teamtailor:example-tech:9", Source = Feed.Source });
        } else {
            Classified(finnAd);
            FeedAd(feedTitle);
        }

        await RunAsync(
            Input([Feed]),
            applyLinkActive ? new FakeSiteHandler(_ => FakeSiteHandler.Body("<html>Søk nå</html>")) : null);

        Assert.Equal([expected], TestDatabase.Rows(db.Connection, statusQuery));
    }

    [Fact]
    public async Task ShouldSilenceAd_WhenMatchedBeforeCarryWindow() {
        Classified(Pending(1, "Carried", "Org One AS"));
        MatchedAt("finn:1", Now.AddDays(-2));
        Classified(Pending(2, "Expired match", "Org Two AS"));
        MatchedAt("finn:2", Now.AddDays(-8));
        Classified(Pending(3, "Shown anyway", "Org Three AS"));
        MatchedAt("finn:3", Now.AddDays(-8));
        AdActionRows.Add(db.Connection, "finn:3", AdActionRows.ShowAnyway);
        Classified(Pending(4, "Published long ago", "Org Four AS") with {
            Published = StoredTime.Format(Today.AddDays(-91)) + "T00:00:00+00:00",
        });
        Classified(Pending(5, "Recent vacancy", "Org Five AS"));
        Classified(Pending(6, "Recent vacancy", "Org Five AS") with { Id = "nav:6", Source = "nav" });
        store.MarkReported(["nav:6"], Now.AddDays(-30));
        Classified(Pending(7, "Old vacancy", "Org Seven AS"));
        Classified(Pending(8, "Old vacancy", "Org Seven AS") with { Id = "nav:8", Source = "nav" });
        store.MarkReported(["nav:8"], Now.AddDays(-100));

        ReportOutcome outcome = await RunAsync(Input([]));

        Assert.Equal(
            ("finn:1,finn:3,finn:7", true, true, true),
            (Among(outcome.ReportedIds), outcome.CarriedIds.Contains("finn:1"),
                outcome.SilentIds.Contains("finn:2"), outcome.SilentIds.Contains("finn:4")));
    }

    private static string Among(IReadOnlyList<string> ids) =>
        string.Join(',', checkedIds.Where(ids.Contains));

    private static ReportInput Input(IReadOnlyList<EmployerFeed> readFeeds) =>
        new(MatchingFixtures.AllRoles(), version, Today, Now, readFeeds, jobTitles);

    private void Classified(Ad ad, string label = "junior") {
        ads.Upsert(ad);
        ads.SetClassification(ad.Id, AdFixtures.Classification with {
            Label = label,
            Assessment = MatchingEntry.EncodeMatch(MatchingFixtures.StrongMatch, []),
        }, version);
    }

    private void FeedAd(string title) => ads.Upsert(Pending(9, title, "Example Tech") with {
        Id = "teamtailor:example-tech:9",
        Source = Feed.Source,
        Location = "Oslo",
    });

    private void MatchedAt(string adId, DateTimeOffset at) =>
        db.Execute("UPDATE ads SET first_seen = $0, first_classified_at = $0 WHERE id = $1", StoredTime.Format(at), adId);

    private async Task<ReportOutcome> RunAsync(ReportInput input, FakeSiteHandler? site = null) {
        using HttpClient http = new(site ?? new FakeSiteHandler(_ => FakeSiteHandler.Status(HttpStatusCode.NotFound)));
        ReportStage stage = new(ads, http, Clock(), new RecordingRunEvents(), NullLogger.Instance);
        return await stage.RunAsync(input, CancellationToken.None);
    }
}
