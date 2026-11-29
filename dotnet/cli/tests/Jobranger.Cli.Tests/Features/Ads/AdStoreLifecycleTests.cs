using System.Runtime.Versioning;
using Jobranger.Cli.Features.Ads;
using Jobranger.Cli.Storage;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;
using static Jobranger.Cli.Tests.Mocks.AdFixtures;

namespace Jobranger.Cli.Tests.Features.Ads;

[UnsupportedOSPlatform("windows")]
public sealed class AdStoreLifecycleTests : IDisposable {
    private static readonly DateTimeOffset windowStart = new(2026, 9, 30, 0, 0, 0, TimeSpan.Zero);
    private static readonly string[] none = [];

    private readonly TestDatabase db = new();
    private readonly FakeTimeProvider clock = Clock();
    private readonly AdStore store;

    public AdStoreLifecycleTests() {
        store = new(db.Connection, clock);
    }

    public void Dispose() => db.Dispose();

    public static TheoryData<string?, bool, bool, bool[], bool[], string[]> WideAdRuns() => new() {
        { "2026-10-02T00:00:00+00:00", true, true, [false], [false], ["nav:1"] },
        { "2026-09-20T00:00:00+00:00", true, true, [false], [false], [Primary.Id, "nav:1"] },
        { "2026-10-02T00:00:00+00:00", true, true, [false], [true], [Primary.Id, "nav:1"] },
        { null, false, false, [false], [false], ["nav:1"] },
        { "2026-09-20T00:00:00+00:00", true, true, [true, false], [false, false], ["nav:1"] },
        { null, false, false, [false, true], [false, false], [Primary.Id, "nav:1"] },
    };

    [Theory]
    [MemberData(nameof(WideAdRuns))]
    public void ShouldCloseWideAd_WhenMissingInsideWindow(
        string? published, bool unlisted, bool windowed, bool[] categoryRuns, bool[] recentRuns, string[] expected) {
        store.Upsert(published is null ? Primary : Primary with { Published = published });
        store.Upsert(Primary with { Id = "nav:1", Source = "nav", SourceId = "1" });
        if (unlisted) {
            store.MarkCategoryUnlisted([Primary.Id]);
        }

        for (int run = 0; run < categoryRuns.Length; run++) {
            store.SyncFinnActive(
                categoryRuns[run] ? [Primary.Id] : none, recentRuns[run] ? [Primary.Id] : none, windowed ? windowStart : null);
        }

        Assert.Equal(expected.Order(), ActiveIds().Order());
    }

    [Fact]
    public void ShouldClearClosedTime_WhenAdReturns() {
        store.Upsert(Primary);
        store.SyncSourceActive("finn", none);
        long closedBefore = store.ClosedSince(StoredTime.Format(Now));

        store.SyncSourceActive("finn", [Primary.Id]);

        Ad reopened = store.Active().Single();
        Assert.Equal((1L, null), (closedBefore, reopened.ClosedAt));
    }

    private List<string> ActiveIds() => [.. store.Active().Select(ad => ad.Id)];
}
