using Jobranger.Cli.Features.Digest;
using Jobranger.Cli.Tests.Mocks;
using DigestEntry = Jobranger.Cli.Features.Digest.Digest;

namespace Jobranger.Cli.Tests.Features.Digest;

public sealed class TerminalLinesTests {
    private static readonly DigestCard matchCard = DigestFixtures.Card with {
        Title = "Data Engineer",
        DisplayTitle = null,
        Company = "Havbris Data AS",
        Location = "Trondheim",
        DeadlineDate = new DateOnly(2026, 10, 10),
        Fit = DigestFit.Strong,
    };

    [Fact]
    public void ShouldDropEscapeCharacters_WhenTitleHasThem() {
        DigestCard card = matchCard with { Title = "\u001b[2JData" };

        Assert.Equal(
            "  Strong fit    [2JData                Havbris Data AS   Trondheim   10 Oct",
            DigestEntry.MatchLine(card, DigestFixtures.English));
    }
}
