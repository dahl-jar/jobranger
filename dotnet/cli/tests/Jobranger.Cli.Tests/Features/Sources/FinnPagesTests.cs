using Jobranger.Cli.Features.Sources;
using static Jobranger.Cli.Tests.Mocks.SourceFixtures;

namespace Jobranger.Cli.Tests.Features.Sources;

public sealed class FinnPagesTests {
    [Fact]
    public void ShouldReadSearchDocs_WhenPageIsFinnSearch() {
        FinnSearchPage page = FinnPages.ParseSearch(SourceTestData("finn_search.html"));

        Assert.Equal(
            (542, 50, FinnListing("400000001") with {
                Title = "Utvikler 1",
                Published = "2026-08-19T07:20:50+00:00",
                Deadline = "2026-09-13T21:59:59.999000+00:00",
            }),
            (page.MatchCount, page.Listings.Count, page.Listings[0]));
    }

    [Fact]
    public void ShouldReadJobPostingText_WhenAdHasLdJson() {
        string text = FinnPages.ParseDescription(SourceTestData("finn_ad.html"));

        Assert.Equal((true, false), (text.Contains("Shopify", StringComparison.Ordinal), text.Contains("<p", StringComparison.Ordinal)));
    }
}
