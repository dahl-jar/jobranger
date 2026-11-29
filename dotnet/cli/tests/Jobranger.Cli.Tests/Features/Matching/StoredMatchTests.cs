using System.Text.Json.Nodes;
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

    [Fact]
    public void ShouldStoreMatchTextUnescaped_WhenTextIsNotAscii() {
        string? stored = MatchingEntry.EncodeMatch(MatchingFixtures.StrongMatch with { Reason = "Krever norsk på høyt nivå" }, []);

        Assert.Contains("\"reason\": \"Krever norsk på høyt nivå\"", stored, StringComparison.Ordinal);
    }

}
