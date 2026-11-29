using System.Runtime.Versioning;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Ads;
using Jobranger.Cli.Features.Delivery;
using Jobranger.Cli.Features.Digest;
using Jobranger.Cli.Features.Runs;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;
using AdsEntry = Jobranger.Cli.Features.Ads.Ads;
using RunsEntry = Jobranger.Cli.Features.Runs.Runs;

namespace Jobranger.Cli.Tests.Features.Delivery;

[UnsupportedOSPlatform("windows")]
public sealed class DigestInputsTests : IDisposable {
    private const string twinTitle = "Developer";
    private const string twinCompany = "Org One AS";
    private const int runLimit = 2;

    private static readonly AppConfig config = DeliveryFixtures.Config(DeliveryFixtures.ResendEmail);

    private readonly TestDatabase db = new();
    private readonly FakeTimeProvider time = AdFixtures.Clock();
    private readonly AdsEntry ads;
    private readonly AdStore store;

    public DigestInputsTests() {
        ads = new AdsEntry(db.Connection, time);
        store = new AdStore(db.Connection, time);
    }

    public void Dispose() => db.Dispose();

    [Fact]
    public void ShouldKeepShownAnywayAd_WhenRulesWouldHideIt() {
        Ad ad = DeliveryFixtures.Stored(
            ads, RunFixtures.Pending(1, twinTitle, twinCompany), DeliveryFixtures.Classification with { IsProgrammingJob = false });
        store.MarkAd(ad.Id, AdAction.ShowAnyway, time.GetUtcNow());

        DigestInput input = Input(DeliveryFixtures.Result(ad));

        Assert.Equal(ad.Id, Assert.Single(input.Cards).Id);
    }

    private DigestInput Input(RunResult result) =>
        DigestInputs.From(ads, RunsEntry.Recent(db.Connection, runLimit), result, config, time.GetUtcNow());
}
