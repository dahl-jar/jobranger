using Jobranger.Cli.Catalogue;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Sources;
using static Jobranger.Cli.Tests.Mocks.SourceFixtures;
using SourcesEntry = Jobranger.Cli.Features.Sources.Sources;

namespace Jobranger.Cli.Tests.Features.Sources;

public sealed class SourcesTests {
    private static readonly IReadOnlyList<EmployerFeed> feeds = [AshbyFeed, TeamtailorFeed];

    [Theory]
    [InlineData(true, true, false, false, false, "FinnSource:finn,NavSource:nav")]
    [InlineData(false, true, false, false, false, "NavSource:nav")]
    [InlineData(true, false, false, false, false, "FinnSource:finn")]
    [InlineData(false, false, true, false, false, "LinkedInSource:linkedin")]
    [InlineData(false, false, false, true, true, "AshbySource:ashby:example-one,TeamtailorSource:teamtailor:example")]
    [InlineData(false, false, false, false, true, "")]
    public void ShouldListEnabledSources_WhenConfigTurnsThemOn(
        bool finn, bool nav, bool linkedIn, bool employers, bool withFeeds, string expected) {
        SourcesConfig config = new() {
            Finn = finn,
            Nav = nav,
            LinkedIn = linkedIn,
            Employers = employers,
            EmployerFeeds = withFeeds ? feeds : [],
        };

        IReadOnlyList<ISource> sources = SourcesEntry.Enabled(config);

        Assert.Equal(expected, string.Join(',', sources.Select(source => $"{source.GetType().Name}:{source.Name}")));
    }
}
