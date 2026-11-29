using System.Runtime.Versioning;
using Jobranger.Cli.Features.Runs;
using Jobranger.Cli.Features.Sources;
using Jobranger.Cli.Tests.Mocks;
using static Jobranger.Cli.Tests.Mocks.AdFixtures;
using static Jobranger.Cli.Tests.Mocks.RunFixtures;
using AdsEntry = Jobranger.Cli.Features.Ads.Ads;

namespace Jobranger.Cli.Tests.Features.Runs;

[UnsupportedOSPlatform("windows")]
public sealed class AdsBatchWriterTests : IDisposable {
    private const string version = "v1";

    private readonly TestDatabase db = new();
    private readonly AdsEntry ads;
    private readonly AdsBatchWriter writer;

    public AdsBatchWriterTests() {
        ads = new AdsEntry(db.Connection, Clock());
        writer = new AdsBatchWriter(ads, version, Now);
    }

    public void Dispose() => db.Dispose();

    [Fact]
    public void ShouldLeaveTitleLevelLabelOutOfReclassification_WhenPageIsLabelled() {
        ads.Upsert(Pending(1, "Senior utvikler", "Org One AS"));

        writer.Write(Batch("finn") with { Pages = [new PageResult("finn:1", null, null, "senior")] });

        Assert.Equal(
            ("senior", 0, 0),
            (Column("finn:1", "label"), ads.Outdated(version).Count, ads.Pending(3).Count));
    }

    [Theory]
    [InlineData(true, false, "0")]
    [InlineData(false, false, "1")]
    [InlineData(true, true, "1")]
    public void ShouldCloseUnlistedFinnAd_WhenCategoryScanIsComplete(bool complete, bool partial, string active) {
        ads.Upsert(Pending(1, "Utvikler", "Org One AS"));
        db.Execute("UPDATE ads SET category_listed = 1");
        HashSet<string> none = [];

        writer.Write(Batch("finn") with { FinnSync = new FinnSync(none, none, null, [], complete), Partial = partial });

        Assert.Equal(active, Column("finn:1", "active"));
    }

    private string Column(string adId, string expression) =>
        Convert.ToString(db.Scalar($"SELECT {expression} FROM ads WHERE id = $0", adId), System.Globalization.CultureInfo.InvariantCulture)!;
}
