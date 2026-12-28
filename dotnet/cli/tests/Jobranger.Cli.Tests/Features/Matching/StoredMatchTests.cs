using Jobranger.Cli.Features.Matching;
using Jobranger.Cli.Tests.Mocks;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;

namespace Jobranger.Cli.Tests.Features.Matching;

public sealed class StoredMatchTests {
    [Fact]
    public void ShouldRestoreMatch_WhenDecodingEncodedMatch() {
        Match match = MatchingFixtures.StrongMatch with { Status = "stretch", Gaps = ["Qt experience not documented"] };

        Match? decoded = MatchingEntry.DecodeMatch(MatchingEntry.EncodeMatch(match, []));

        Assert.Equal(match, decoded);
    }
}
