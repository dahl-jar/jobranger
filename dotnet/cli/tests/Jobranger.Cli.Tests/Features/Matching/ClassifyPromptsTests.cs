using Jobranger.Cli.Features.Matching;
using Jobranger.Cli.Tests.Mocks;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;

namespace Jobranger.Cli.Tests.Features.Matching;

public sealed class ClassifyPromptsTests {
    private static readonly DateOnly assessmentDate = new(2026, 10, 9);

    [Theory]
    [InlineData("generic_utvikler", "user-generic_utvikler.txt", false)]
    [InlineData("two_years", "user-two_years.txt", false)]
    [InlineData("java_project", "user-java_project.txt", false)]
    [InlineData("unknown", "user-no-description.txt", true)]
    public void ShouldEqualGolden_WhenBuildingAdJson(string caseId, string golden, bool withoutDescription) {
        AdView ad = MatchingCases.Ad(MatchingCases.All()[caseId]);
        if (withoutDescription) {
            ad = ad with { Description = null };
        }

        PromptText prompt = MatchingEntry.BuildPrompt(ad, "system", assessmentDate, []);

        Assert.Equal(MatchingFixtures.GoldenText("Prompts", golden), prompt.User);
    }
}
