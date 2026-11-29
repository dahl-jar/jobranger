using System.Runtime.Versioning;
using Jobranger.Cli.Features.Ads;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;
using static Jobranger.Cli.Tests.Mocks.AdFixtures;
using AdsEntry = Jobranger.Cli.Features.Ads.Ads;

namespace Jobranger.Cli.Tests.Features.Ads;

[UnsupportedOSPlatform("windows")]
public sealed class AdsTests : IDisposable {
    private const int maxAttempts = 3;

    private readonly TestDatabase db = new();
    private readonly FakeTimeProvider clock = Clock();
    private readonly AdsEntry ads;
    private readonly AdStore store;

    public AdsTests() {
        ads = new(db.Connection, clock);
        store = new(db.Connection, clock);
    }

    public void Dispose() => db.Dispose();

    [Fact]
    public void ShouldStoreAdOnce_WhenUpsertedTwice() {
        bool first = ads.Upsert(Primary);

        bool second = ads.Upsert(Primary);

        Assert.Equal([true, false], [first, second]);
    }

    [Fact]
    public void ShouldLeaveOutAd_WhenLabelAttemptsRunOut() {
        Ad fresh = Numbered(1) with { Description = "krav: 5 års erfaring", Assessment = null };
        Ad exhausted = Numbered(2) with { Description = "ingen krav", Assessment = null };
        ads.Upsert(fresh);
        ads.Upsert(exhausted);
        store.BumpLabelAttempts([exhausted.Id, exhausted.Id, exhausted.Id]);

        IReadOnlyList<Ad> pending = ads.Pending(maxAttempts);

        Assert.Equal([fresh.Id], pending.Select(ad => ad.Id));
    }

    [Fact]
    public void ShouldReadBackClassification_WhenAdIsClassified() {
        ads.Upsert(Primary with { Assessment = null, AssessmentVersion = null });

        ads.SetClassification(Primary.Id, Classification, CurrentVersion);

        Ad stored = store.ById([Primary.Id]).Single();
        Assert.Equal(
            ("junior", "Build Java services.", false, true, "Backend Developer", "backend", "Java|Søk",
                "Bachelor's degree", Assessment, CurrentVersion),
            (stored.Label, stored.Summary, stored.RequiresMaster, stored.IsProgrammingJob, stored.DisplayTitle,
                stored.RoleType, string.Join('|', stored.Technologies), string.Join('|', stored.Requirements),
                stored.Assessment, stored.AssessmentVersion));
    }

    [Fact]
    public void ShouldLeaveOutAd_WhenAlreadyReported() {
        for (int number = 1; number <= 12; number++) {
            ads.Upsert(number switch {
                4 => Numbered(number) with { Deadline = "2026-10-08" },
                6 => Numbered(number) with { Deadline = "2026-10-09" },
                5 or 7 => Numbered(number) with { RequiresMaster = true },
                _ => Numbered(number),
            });
        }

        ads.MarkReported(["finn:1"], Now);
        store.SetApplyStatus("finn:2", "expired", Now);
        store.SetActive("finn:3", active: false);
        AdActionRows.Add(db.Connection, "finn:7", AdActionRows.ShowAnyway);
        AdActionRows.Add(db.Connection, "finn:8", AdActionRows.Applied);
        AdActionRows.Add(db.Connection, "finn:9", AdActionRows.Skipped);
        AdActionRows.Add(db.Connection, "finn:10", AdActionRows.NotForMe);

        IReadOnlyList<Ad> reportable = ads.Reportable(Today, ad => !ad.RequiresMaster);

        Assert.Equal(["finn:11", "finn:12", "finn:6", "finn:7"], reportable.Select(ad => ad.Id).Order());
    }
}
