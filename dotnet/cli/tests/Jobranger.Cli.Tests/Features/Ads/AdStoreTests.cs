using System.Runtime.Versioning;
using Jobranger.Cli.Features.Ads;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;
using static Jobranger.Cli.Tests.Mocks.AdFixtures;

namespace Jobranger.Cli.Tests.Features.Ads;

[UnsupportedOSPlatform("windows")]
public sealed class AdStoreTests : IDisposable {
    private const int maxAttempts = 3;

    private static readonly string[] skippedLevels = ["senior", "lead"];

    private readonly TestDatabase db = new();
    private readonly FakeTimeProvider clock = Clock();
    private readonly AdStore store;

    public AdStoreTests() {
        store = new(db.Connection, clock);
    }

    public void Dispose() => db.Dispose();

    [Theory]
    [InlineData(null)]
    [InlineData("error")]
    public void ShouldGiveFreshAttempts_WhenUnassessedAdIsOutdated(string? label) {
        store.Upsert(Primary with { Label = label, Description = "Build Java services.", AssessmentVersion = OutdatedVersion });
        store.BumpLabelAttempts([Primary.Id, Primary.Id, Primary.Id]);

        store.ResetUnassessed(CurrentVersion);

        Ad pending = store.PendingClassification(maxAttempts).Single();
        string? stored = (string?)db.Scalar("SELECT label_attempts || '|' || assessment_version FROM ads");
        Assert.Equal((Primary.Id, "0|" + CurrentVersion), (pending.Id, stored));
    }

    [Fact]
    public void ShouldStopListingDescription_WhenThreeFetchesFailed() {
        store.Upsert(Primary);
        store.Upsert(Numbered(2));
        store.Upsert(Numbered(3));
        store.SetLabel("finn:3", "senior", CurrentVersion);
        for (int attempt = 0; attempt < maxAttempts; attempt++) {
            store.BumpDescriptionAttempts(Primary.Id);
        }
        store.BumpDescriptionAttempts("finn:2");

        IReadOnlyList<Ad> pending = store.PendingDescription(skippedLevels);

        Assert.Equal(["finn:2"], pending.Select(ad => ad.Id));
    }
}
