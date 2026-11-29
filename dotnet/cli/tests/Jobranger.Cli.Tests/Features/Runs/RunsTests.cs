using System.Runtime.Versioning;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Providers;
using Jobranger.Cli.Features.Runs;
using Jobranger.Cli.Features.Sources;
using Jobranger.Cli.Files;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Time.Testing;
using static Jobranger.Cli.Tests.Mocks.RunFixtures;
using AdsEntry = Jobranger.Cli.Features.Ads.Ads;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;
using ProfilesEntry = Jobranger.Cli.Features.Profiles.Profiles;
using RunsEntry = Jobranger.Cli.Features.Runs.Runs;

namespace Jobranger.Cli.Tests.Features.Runs;

[UnsupportedOSPlatform("windows")]
public sealed class RunsTests : IDisposable {
    private static readonly string profilePath = MatchingFixtures.TestData("profile_user.yaml");

    private readonly TestDatabase db = new();
    private readonly TempDir dir = new();
    private readonly Paths paths;
    private readonly FakeTimeProvider time = AdFixtures.Clock();
    private readonly AdsEntry ads;

    public RunsTests() {
        paths = TempPaths(dir);
        ads = new AdsEntry(db.Connection, time);
    }

    public void Dispose() {
        db.Dispose();
        dir.Dispose();
    }

    [Fact]
    public async Task ShouldSkipRun_WhenLockIsHeld() {
        using FileLock? held = FileLock.TryAcquire(paths.RunLockPath(), NullLogger.Instance);

        RunResult result = await RunAsync(FakeModelClient.Answering(JavaReply), [], null, null, TestContext.Current.CancellationToken);

        Assert.Equal((RunStatus.Locked, (long?)null, 0), (result.Status, result.RunId, RunRows().Count));
    }

    [Fact]
    public async Task ShouldUseLocalDay_WhenLocalAndUtcDatesDiffer() {
        time.SetUtcNow(new DateTimeOffset(2026, 10, 26, 23, 30, 0, TimeSpan.Zero));
        time.SetLocalTimeZone(TimeZoneInfo.CreateCustomTimeZone("plus-two", TimeSpan.FromHours(2), "plus-two", "plus-two"));
        ads.Upsert(Pending(1, "Utvikler", "Org One AS"));
        ads.Upsert(Pending(2, "Tester", "Org Two AS") with { Deadline = "2026-10-26" });
        db.Execute("UPDATE ads SET label = 'junior', is_programming_job = 0 WHERE id = 'finn:2'");
        FakeModelClient client = FakeModelClient.Answering(JavaReply);

        await RunAsync(client, [], null, null, TestContext.Current.CancellationToken);

        Assert.Equal(
            (true, "deadline"),
            (client.Prompts[0].User.StartsWith("Assessment date: 2026-10-27", StringComparison.Ordinal),
                (string?)db.Scalar("SELECT closed_reason FROM ads WHERE id = 'finn:2'")));
    }

    [Fact]
    public async Task ShouldCiteContextNotes_WhenContextHasAbout() {
        ads.Upsert(Pending(1, "Utvikler", "Org One AS"));
        ProfilesEntry.SaveContext(
            paths.ContextPath(), ProfilesEntry.WithAbout(new(), ContextFixtures.About), NullLogger.Instance);
        FakeModelClient client = FakeModelClient.Answering(JavaReply);

        await RunAsync(client, [], null, null, TestContext.Current.CancellationToken);

        Assert.Contains("Candidate notes, written or uploaded by the candidate:", client.Prompts[0].System, StringComparison.Ordinal);
    }

    [Theory]
    [InlineData(false, null)]
    [InlineData(true, "expired")]
    public async Task ShouldKeepAd_WhenEmployerFeedWasNotRead(bool feedRead, string? expected) {
        ads.Upsert(Pending(1, "Kotlin-utvikler", "Example Tech AS") with { Id = "nav:1", Source = "nav" });
        ISource source;
        if (feedRead) {
            ads.Upsert(Pending(9, "Java-utvikler", "Example Tech AS") with { Id = "teamtailor:example-tech:9", Source = Feed.Source });
            SourceBatch listed = Batch(Feed.Source) with { ListedIds = new HashSet<string> { "teamtailor:example-tech:9" } };
            source = ScriptedSource.Done(Feed.Source, listed);
        } else {
            source = new ScriptedSource(Feed.Source, _ => throw new SourceException("feed failed", null));
        }
        AppConfig config = RunFixtures.Config(profilePath, new SourcesConfig { Nav = false, Employers = true, EmployerFeeds = [Feed] });

        await RunAsync(null, [source], config, null, TestContext.Current.CancellationToken);

        Assert.Equal(expected, db.Scalar("SELECT apply_status FROM ads WHERE id = 'nav:1'"));
    }

    [Theory]
    [InlineData(true, 1L)]
    [InlineData(false, 0L)]
    public async Task ShouldKeepAdOpen_WhenFeedFailsWithPartialBatch(bool feedFails, long expectedActive) {
        ads.Upsert(Pending(1, "Kotlin-utvikler", "Example Tech AS") with { Id = "teamtailor:example-tech:1", Source = Feed.Source });
        SourceBatch listed = Batch(Feed.Source) with { ListedIds = new HashSet<string>() };
        ISource source = feedFails
            ? new ScriptedSource(Feed.Source, _ => throw new SourceException("feed failed", listed))
            : ScriptedSource.Done(Feed.Source, listed);

        await RunAsync(null, [source], null, null, TestContext.Current.CancellationToken);

        Assert.Equal(expectedActive, db.Scalar("SELECT active FROM ads WHERE id = 'teamtailor:example-tech:1'"));
    }

    [Theory]
    [InlineData(null, 0, false)]
    [InlineData("claude-unlisted", 1, true)]
    public async Task ShouldPauseRun_WhenMonthlyLimitIsReached(string? model, int limit, bool unpriced) {
        ads.Upsert(Pending(1, "Utvikler", "Org One AS"));
        FakeModelClient client = FakeModelClient.Answering(JavaReply);
        AppConfig config = Limited(limit);
        if (model is not null) {
            config = config with { Model = config.Model with { Model = model } };
        }

        RunResult result = await RunAsync(client, [], config, null, TestContext.Current.CancellationToken);

        Assert.Equal(
            (true, 1, unpriced, 0),
            (result.BudgetPaused, result.Pending, result.UnpricedLimit, client.Calls));
    }

    private static AppConfig Limited(decimal limit) {
        AppConfig config = RunFixtures.Config(profilePath);
        return config with { Model = config.Model with { MonthlyLimitUsd = limit } };
    }

    private List<string> RunRows() => TestDatabase.Rows(db.Connection, RunFixtures.RunRowsQuery);

    private async Task<RunResult> RunAsync(
        IModelClient? client,
        IReadOnlyList<ISource> sources,
        AppConfig? config,
        FakeSiteHandler? site,
        CancellationToken cancellationToken) {
        using HttpClient http = new(site ?? new FakeSiteHandler(_ => FakeSiteHandler.Body("<html>Søk nå</html>")));
        RunsEntry runs = Create(db, paths, http, client, sources, time);
        return await runs.RunAsync(
            new RunRequest(config ?? RunFixtures.Config(profilePath), new RecordingRunEvents()), cancellationToken);
    }
}
