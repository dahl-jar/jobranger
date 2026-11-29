using Jobranger.Cli.Features.Digest;
using Jobranger.Cli.Tests.Mocks;
using DigestEntry = Jobranger.Cli.Features.Digest.Digest;

namespace Jobranger.Cli.Tests.Features.Digest;

public sealed class DigestBuildTests {
    private static readonly DateOnly today = DigestFixtures.Today;
    private static readonly DigestInput input = DigestFixtures.Input;

    [Theory]
    [InlineData("2026-10-07", false, false)]
    [InlineData("2026-10-08", false, true)]
    [InlineData("2026-10-20", true, false)]
    public void ShouldKeepCard_WhenDeadlineIsToday(string deadline, bool applyExpired, bool kept) {
        DigestCard card = DigestFixtures.Due("finn:1", deadline) with { ApplyExpired = applyExpired };

        DigestData data = DigestEntry.Build(input with { Cards = [card] }, today);

        string[] expected = kept ? ["finn:1"] : [];
        Assert.Equal(expected, Ids([.. data.ApplySoon, .. data.NewToday, .. data.Carried]));
    }

    private static string[] Ids(IReadOnlyList<DigestCard> cards) => [.. cards.Select(card => card.Id)];
}
