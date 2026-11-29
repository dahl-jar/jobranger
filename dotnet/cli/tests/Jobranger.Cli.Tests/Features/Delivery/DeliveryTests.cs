using System.Runtime.Versioning;
using System.Text.Json.Nodes;
using Jobranger.Cli.Features.Ads;
using Jobranger.Cli.Features.Delivery;
using Jobranger.Cli.Features.Runs;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;
using AdsEntry = Jobranger.Cli.Features.Ads.Ads;

namespace Jobranger.Cli.Tests.Features.Delivery;

[UnsupportedOSPlatform("windows")]
public sealed class DeliveryTests : IDisposable {
    private const int cutAdCount = 400;
    private const int summaryLength = 280;

    private readonly TestDatabase db = new();
    private readonly FakeTimeProvider time = AdFixtures.Clock();
    private readonly AdsEntry ads;

    public DeliveryTests() {
        ads = new AdsEntry(db.Connection, time);
    }

    public void Dispose() => db.Dispose();

    [Theory]
    [InlineData(200)]
    [InlineData(500)]
    public async Task ShouldMarkAdsReported_WhenEmailIsSent(int status) {
        bool sent = status == 200;
        Ad shown = StoredAd(1);
        Ad silent = StoredAd(2);
        RunResult run = DeliveryFixtures.Result(shown) with { SilentIds = [silent.Id] };

        DeliveryResult result = await DeliverAsync(FakeApiHandler.Json(status, DeliveryFixtures.EmptyJson), run);

        Assert.Equal(sent ? DeliveryFixtures.Address : null, result.EmailTo);
        Assert.Equal(sent ? null : "Resend answered 500.", result.EmailError);
        string[] reported = sent ? [shown.Id, silent.Id] : [silent.Id];
        Assert.Equal(reported, DeliveryFixtures.ReportedIds(db));
    }

    [Theory]
    [InlineData("failed source", 1)]
    [InlineData("budget", 1)]
    [InlineData("provider down", 1)]
    [InlineData("pass failed", 1)]
    [InlineData("due soon", 1)]
    [InlineData("carried over", 1)]
    [InlineData("no news", 0)]
    public async Task ShouldSendNotice_WhenRunHasNoMatches(string notice, int requests) {
        FakeApiHandler handler = FakeApiHandler.Json(200, DeliveryFixtures.EmptyJson);
        RunResult result = notice switch {
            "failed source" => DeliveryFixtures.Result() with { FailedSources = ["finn"] },
            "budget" => DeliveryFixtures.Result() with { ModelStopped = StopReason.Budget, Pending = 4 },
            "pass failed" => DeliveryFixtures.Result() with { Status = RunStatus.Failed, FailedSources = ["finn"] },
            "due soon" => DeliveryFixtures.Result(DeliveryFixtures.Stored(
                ads, RunFixtures.Pending(1, "Developer", "Org AS") with { Deadline = "2026-10-12" })),
            "carried over" => CarriedOver(StoredAd(1)),
            "no news" => DeliveryFixtures.Result(),
            _ => DeliveryFixtures.Result() with { ModelStopped = StopReason.ProviderDown, Pending = 4 },
        };

        await DeliverAsync(handler, result);

        Assert.Equal(requests, handler.Requests.Count);
    }

    [Theory]
    [InlineData(nameof(RunStatus.Locked))]
    [InlineData(nameof(RunStatus.Cancelled))]
    public async Task ShouldNotDeliver_WhenPassDidNotFinish(string status) {
        Ad silent = StoredAd(1);
        Ad reported = StoredAd(2);
        FakeApiHandler handler = FakeApiHandler.Json(200, DeliveryFixtures.EmptyJson);
        RunResult run = DeliveryFixtures.Result(reported) with {
            Status = Enum.Parse<RunStatus>(status),
            SilentIds = [silent.Id],
        };

        DeliveryResult result = await DeliverAsync(handler, run);

        Assert.Equal(new DeliveryResult(), result);
        Assert.Empty(handler.Requests);
        Assert.Empty(DeliveryFixtures.ReportedIds(db));
    }

    [Fact]
    public async Task ShouldMarkOnlyShownAds_WhenDigestIsCutForSize() {
        Ad[] stored = [.. Enumerable.Range(1, cutAdCount).Select(index => DeliveryFixtures.Stored(
            ads,
            RunFixtures.Pending(index, $"Developer {index}", $"Org {index} AS"),
            DeliveryFixtures.Classification with { Summary = new string('x', summaryLength) }))];
        FakeApiHandler handler = FakeApiHandler.Json(200, DeliveryFixtures.EmptyJson);

        await DeliverAsync(handler, DeliveryFixtures.Result(stored));

        string html = Payload(handler, "html");
        string[] shown = [.. stored
            .Where(ad => html.Contains($"\"{ad.Url}\"", StringComparison.Ordinal))
            .Select(ad => ad.Id)
            .Order(StringComparer.Ordinal)];
        Assert.InRange(shown.Length, 1, cutAdCount - 1);
        Assert.Equal(shown, DeliveryFixtures.ReportedIds(db));
    }

    private static RunResult CarriedOver(Ad ad) => DeliveryFixtures.Result(ad) with { CarriedIds = [ad.Id] };

    private static string Payload(FakeApiHandler handler, string field) =>
        (string)JsonNode.Parse(handler.Last.Text)![field]!;

    private Ad StoredAd(int index) =>
        DeliveryFixtures.Stored(ads, RunFixtures.Pending(index, $"Developer {index}", $"Org {index} AS"));

    private Task<DeliveryResult> DeliverAsync(FakeApiHandler handler, RunResult result) =>
        DeliveryFixtures.Create(db, handler, time).DeliverAsync(
            DeliveryFixtures.Config(DeliveryFixtures.ResendEmail), result, TestContext.Current.CancellationToken);
}
