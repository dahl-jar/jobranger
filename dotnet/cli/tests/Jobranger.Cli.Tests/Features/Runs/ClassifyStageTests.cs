using System.Collections.Concurrent;
using System.Globalization;
using System.Runtime.Versioning;
using System.Text.Json.Nodes;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Budget;
using Jobranger.Cli.Features.Providers;
using Jobranger.Cli.Features.Runs;
using Jobranger.Cli.Http;
using Jobranger.Cli.Storage;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Logging.Testing;
using Microsoft.Extensions.Time.Testing;
using static Jobranger.Cli.Tests.Mocks.RunFixtures;
using AdsEntry = Jobranger.Cli.Features.Ads.Ads;
using BudgetEntry = Jobranger.Cli.Features.Budget.Budget;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;

namespace Jobranger.Cli.Tests.Features.Runs;

[UnsupportedOSPlatform("windows")]
public sealed class ClassifyStageTests : IDisposable {
    private const string version = MatchingFixtures.Version;
    private const string labelsQuery = "SELECT label FROM ads ORDER BY id";
    private const string assessedQuery = "SELECT label || '|' || assessment_version FROM ads";
    private const string busyAd = "finn:2";
    private const int longDescriptionChars = 200_000;
    private const decimal shortCallUsd = 0.01m;
    private const decimal longCallUsd = 0.12m;
    private const decimal longLimitUsd = 0.26m;
    private const decimal remainingLimitUsd = 0.14m;
    private const decimal belowCallLimitUsd = 0.02m;
    private const int attemptRuns = 3;
    private const int refusedRuns = 4;
    private const string devicesVersion = "4";
    private const string attemptsQuery = "SELECT COALESCE(label, 'NULL') || '|' || label_attempts FROM ads ORDER BY id";

    private static readonly ModelPrices prices = new(1m, 5m, 0.1m, 1.25m, 2m);
    private static readonly PromptSetup prompt =
        new("system text", version, MatchingFixtures.EvidenceIds, MatchingFixtures.EducationIds);

    private static readonly TimeSpan lateReplyDelay = TimeSpan.FromMilliseconds(50);

    private readonly TestDatabase db = new();
    private readonly FakeTimeProvider time = AdFixtures.Clock();
    private readonly AdsEntry ads;
    private readonly RecordingRunEvents events = new();
    private readonly ClassifyStage stage;

    public ClassifyStageTests() {
        ads = new AdsEntry(db.Connection, time);
        stage = StageWith(events, NullLogger.Instance);
    }

    public static TheoryData<decimal> LimitsBelowAnyCall() => [0m, belowCallLimitUsd];

    public void Dispose() => db.Dispose();

    [Fact]
    public async Task ShouldStoreClassification_WhenNextCallIsStillRunning() {
        ads.Upsert(Pending(1, "Utvikler", "Org One AS"));
        ads.Upsert(Pending(2, "Tester", "Org Two AS"));
        TaskCompletionSource gate = new(TaskCreationOptions.RunContinuationsAsynchronously);
        FakeModelClient client = null!;
        client = new FakeModelClient(async (_, _) => {
            if (client.Calls == 2) {
                await gate.Task;
            }
            return FakeModelClient.Reply(JavaReply);
        });

        Task<ClassifyOutcome> running = stage.RunAsync(Input(client), CancellationToken.None);
        await TestWaits.UntilAsync(() => client.Calls == 2);
        string? firstLabel = (string?)db.Scalar("SELECT label FROM ads WHERE id = 'finn:1'");
        gate.SetResult();
        await running;

        Assert.Equal("junior", firstLabel);
    }

    [Theory]
    [InlineData(null, null, null, 1, "junior,junior")]
    [InlineData("junior", 1, version, 0, "junior,junior")]
    [InlineData("error", 1, version, 1, "error,junior")]
    [InlineData("junior", null, version, 1, "junior,junior")]
    [InlineData("junior", 1, "old-version", 1, "junior,junior")]
    public async Task ShouldClassifyWholeGroup_WhenDuplicatesArePending(
        string? label, int? isProgrammingJob, string? matchVersion, int expectedCalls, string expectedLabels) {
        ads.Upsert(Pending(1, "Utvikler", "Org One AS"));
        if (label is not null) {
            ads.SetClassification("finn:1", AdFixtures.Classification with {
                Label = label,
                Assessment = MatchingEntry.EncodeMatch(MatchingFixtures.StrongMatch with { Version = matchVersion! }, []),
            }, version);
            db.Execute("UPDATE ads SET is_programming_job = $0 WHERE id = 'finn:1'", isProgrammingJob);
        }
        ads.Upsert(Pending(2, "Utvikler", "Org One AS") with { Id = "nav:2", Source = "nav" });
        FakeModelClient client = FakeModelClient.Answering(JavaReply);

        await stage.RunAsync(Input(client), CancellationToken.None);

        Assert.Equal((expectedCalls, expectedLabels), (client.Calls, Labels()));
    }

    [Theory]
    [InlineData("BadRequest", "error,junior")]
    [InlineData("Auth", "NULL,NULL")]
    public async Task ShouldLabelAdError_WhenProviderRejectsItsContentEveryRun(string kind, string expected) {
        await RunWithFirstAdRefused(Enum.Parse<ApiErrorKind>(kind));

        Assert.Equal(expected, Labels());
    }

    [Fact]
    public async Task ShouldBumpAttempts_WhenReplyIsTruncated() {
        ads.Upsert(Pending(1, "Utvikler", "Org One AS"));
        FakeModelClient client = new((_, _) => Task.FromResult(FakeModelClient.Reply(JavaReply, StopKind.Truncated)));

        await stage.RunAsync(Input(client), CancellationToken.None);

        Assert.Equal(["1|NULL"], TestDatabase.Rows(db.Connection, "SELECT label_attempts, label FROM ads"));
    }

    [Theory]
    [InlineData("0.5", "0.500000")]
    [InlineData(null, "0.000200")]
    public async Task ShouldRecordCost_WhenReplyArrives(string? reported, string expected) {
        ads.Upsert(Pending(1, "Utvikler", "Org One AS"));
        decimal? cost = reported is null ? null : decimal.Parse(reported, CultureInfo.InvariantCulture);
        FakeModelClient client = new((_, _) => Task.FromResult(FakeModelClient.Reply(JavaReply, cost: cost)));

        await stage.RunAsync(Input(client), CancellationToken.None);

        Assert.Equal([expected], TestDatabase.Rows(db.Connection, "SELECT printf('%.6f', cost_usd) FROM usage_days"));
    }

    [Fact]
    public async Task ShouldStopNewCalls_WhenBudgetRunsOutMidRun() {
        UpsertAds(10);
        FakeModelClient client = new((_, _) => Task.FromResult(FakeModelClient.Reply(JavaReply, cost: 1m)));

        FakeLogger logger = new();

        ClassifyOutcome outcome = await StageWith(events, logger).RunAsync(Input(client, limit: 2.50m), CancellationToken.None);

        Assert.Equal(
            (2, new ClassifyOutcome(8, StopReason.Budget), "classify.budget_paused"),
            (client.Calls, outcome, logger.LatestRecord.Id.Name));
    }

    [Fact]
    public async Task ShouldReserveLongPromptCost_WhenStartingCall() {
        UpsertAds(1);
        for (int index = 2; index <= 5; index++) {
            ads.Upsert(Pending(index, "Utvikler", "Org" + index.ToString(CultureInfo.InvariantCulture) + " AS") with {
                Description = new string('x', longDescriptionChars),
            });
        }
        FakeModelClient client = new((prompt, _) => Task.FromResult(FakeModelClient.Reply(
            JavaReply, cost: prompt.User.Length > longDescriptionChars ? longCallUsd : shortCallUsd)));

        await stage.RunAsync(Input(client, limit: longLimitUsd), CancellationToken.None);

        decimal spent = (decimal)(double)db.Scalar("SELECT cost_usd FROM usage_days")!;
        Assert.Equal((3, shortCallUsd + (2 * longCallUsd)), (client.Calls, spent));
    }

    [Theory]
    [MemberData(nameof(LimitsBelowAnyCall))]
    public async Task ShouldKeepAdsPending_WhenNoCallFitsLimit(decimal limit) {
        UpsertAds(2);
        FakeModelClient client = FakeModelClient.Answering(JavaReply);
        ClassifyOutcome outcome = new(0, null);

        for (int run = 0; run < attemptRuns; run++) {
            outcome = await stage.RunAsync(Input(client, limit: limit), CancellationToken.None);
        }

        Assert.Equal(("NULL|0,NULL|0", StopReason.Budget), (Attempts(), outcome.Stopped));
    }

    [Theory]
    [InlineData(1, "junior|0,NULL|0,junior|0")]
    [InlineData(3, "junior|0,junior|0,junior|0,NULL|0,junior|0")]
    public async Task ShouldKeepLongAdPending_WhenOnlyRemainingBudgetIsTooSmall(int shortAdsBefore, string expected) {
        UpsertAds(shortAdsBefore);
        ads.Upsert(Pending(shortAdsBefore + 1, "Utvikler", $"Org{shortAdsBefore + 1} AS") with {
            Description = new string('x', longDescriptionChars),
        });
        ads.Upsert(Pending(shortAdsBefore + 2, "Utvikler", $"Org{shortAdsBefore + 2} AS"));
        FakeModelClient client = FakeModelClient.Answering(JavaReply);

        ClassifyOutcome outcome = await stage.RunAsync(Input(client, limit: remainingLimitUsd), CancellationToken.None);

        Assert.Equal((expected, StopReason.Budget), (Attempts(), outcome.Stopped));
    }

    [Theory]
    [InlineData("Server")]
    [InlineData("Connection")]
    public async Task ShouldStopAsProviderDown_WhenThreeCallsFailInARow(string kind) {
        UpsertAds(2);
        FakeModelClient client = new((_, _) => throw new ApiException(Enum.Parse<ApiErrorKind>(kind), "model call failed"));

        ClassifyOutcome outcome = await stage.RunAsync(Input(client), CancellationToken.None);

        Assert.Equal((new ClassifyOutcome(2, StopReason.ProviderDown), 3), (outcome, client.Calls));
    }

    [Fact]
    public async Task ShouldRecordSpendOfRunningCalls_WhenStageThrows() {
        UpsertAds(5);
        string[] lateAds = ["finn:4", "finn:5"];
        FakeModelClient client = new(async (prompt, token) => {
            if (lateAds.Contains(FakeModelClient.AdId(prompt))) {
                await Task.Delay(Timeout.InfiniteTimeSpan, token).ConfigureAwait(ConfigureAwaitOptions.SuppressThrowing);
                await Task.Delay(lateReplyDelay, TestContext.Current.CancellationToken);
            }
            return FakeModelClient.Reply(JavaReply);
        });

        Task<ClassifyOutcome> running = StageWith(new FailingRunEvents(2), NullLogger.Instance)
            .RunAsync(Input(client), CancellationToken.None);

        await Assert.ThrowsAsync<InvalidOperationException>(() => running.WaitAsync(TestWaits.Step, TestContext.Current.CancellationToken));
        Assert.Equal(5L, db.Scalar("SELECT calls FROM usage_days"));
    }

    [Fact]
    public async Task ShouldRethrowStageFailure_WhenSpendCannotBeRecorded() {
        UpsertAds(3);
        FakeModelClient client = new(async (prompt, token) => {
            if (FakeModelClient.AdId(prompt) == busyAd) {
                await Task.Delay(Timeout.InfiniteTimeSpan, token).ConfigureAwait(ConfigureAwaitOptions.SuppressThrowing);
                db.Execute("DROP TABLE usage_days");
            }
            return FakeModelClient.Reply(JavaReply);
        });
        FakeLogger logger = new();

        Task<ClassifyOutcome> running = StageWith(new FailingRunEvents(2), logger).RunAsync(Input(client), CancellationToken.None);

        Exception? thrown = await Record.ExceptionAsync(() => running.WaitAsync(TestWaits.Step, TestContext.Current.CancellationToken));
        Assert.Equal(
            (typeof(InvalidOperationException), "classify.spend.failed"),
            (thrown?.GetType(), logger.LatestRecord.Id.Name));
    }

    [Theory]
    [InlineData(false, "junior|" + version)]
    [InlineData(true, "junior|" + AdFixtures.OutdatedVersion)]
    public async Task ShouldReclassifyAd_WhenAssessmentIsOutdated(bool providerFails, string expected) {
        UpsertOutdated();
        FakeModelClient client = providerFails
            ? new FakeModelClient((_, _) => throw new ApiException(ApiErrorKind.Auth, "model call failed"))
            : FakeModelClient.Answering(JavaReply);

        await stage.RunAsync(Input(client), CancellationToken.None);

        Assert.Equal((1, expected), (client.Calls, (string?)db.Scalar(assessedQuery)));
    }

    [Theory]
    [InlineData(false)]
    [InlineData(true)]
    public async Task ShouldClassifyNewAdsFirst_WhenOutdatedAdsWait(bool newDuplicate) {
        UpsertOutdated();
        ads.Upsert(Pending(2, "Tester", "Org Two AS"));
        if (newDuplicate) {
            ads.SetClassification("finn:2", AdFixtures.Classification, AdFixtures.OutdatedVersion);
            ads.Upsert(Pending(2, "Tester", "Org Two AS") with { Id = "nav:2", Source = "nav" });
        }
        FakeModelClient client = FakeModelClient.Answering(JavaReply);

        await stage.RunAsync(Input(client), CancellationToken.None);

        Assert.Equal("finn:2", FakeModelClient.AdId(client.Prompts[0]));
    }

    [Fact]
    public async Task ShouldKeepOldLabel_WhenUpgradedAdGetsOneBadReply() {
        UpsertOutdated();
        db.Execute("UPDATE ads SET label_attempts = 2");
        new StateStore(db.Connection).Set(StateStore.SchemaVersionKey, devicesVersion);
        Migrations.Migrate(db.Connection, Migrations.All);
        FakeModelClient client = new((_, _) => Task.FromResult(FakeModelClient.Reply(JavaReply, StopKind.Truncated)));

        await stage.RunAsync(Input(client), CancellationToken.None);

        Assert.Equal("junior|" + AdFixtures.OutdatedVersion, db.Scalar(assessedQuery));
    }

    private static ClassifyInput Input(IModelClient? client, decimal? limit = null, PromptSetup? setup = null) {
        AppConfig config = RunFixtures.Config("profile.yaml");
        return new ClassifyInput(
            client is null ? null : new RunModel(client, new JsonObject(), prices),
            setup ?? prompt,
            config with { Model = config.Model with { MonthlyLimitUsd = limit } },
            AdFixtures.Today);
    }

    private ClassifyStage StageWith(IRunEvents sink, ILogger logger) =>
        new(ads, new BudgetEntry(db.Connection), time, sink, logger);

    private void UpsertAds(int count) {
        for (int index = 1; index <= count; index++) {
            ads.Upsert(Pending(index, "Utvikler", "Org" + index.ToString(CultureInfo.InvariantCulture) + " AS"));
        }
    }

    private async Task RunWithFirstAdRefused(ApiErrorKind kind) {
        UpsertAds(2);
        FakeModelClient client = new((prompt, _) => FakeModelClient.AdId(prompt) == "finn:1"
            ? throw new ApiException(kind, "model call failed")
            : Task.FromResult(FakeModelClient.Reply(JavaReply)));
        for (int run = 0; run < refusedRuns; run++) {
            await stage.RunAsync(Input(client), CancellationToken.None);
        }
    }

    private void UpsertOutdated() {
        ads.Upsert(Pending(1, "Utvikler", "Org One AS"));
        ads.SetClassification("finn:1", AdFixtures.Classification, AdFixtures.OutdatedVersion);
    }

    private string Labels() => string.Join(',', TestDatabase.Rows(db.Connection, labelsQuery));

    private string Attempts() => string.Join(',', TestDatabase.Rows(db.Connection, attemptsQuery));
}
