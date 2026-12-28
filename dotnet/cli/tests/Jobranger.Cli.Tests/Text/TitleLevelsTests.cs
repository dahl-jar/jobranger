using Jobranger.Cli.Text;

namespace Jobranger.Cli.Tests.Text;

public sealed class TitleLevelsTests {
    [Theory]
    [InlineData("Junior Tech Lead", null)]
    [InlineData("Seniority", null)]
    [InlineData("Senior\u00B2", null)]
    [InlineData("Senior Tech Lead", TitleLevels.Lead)]
    [InlineData("SENIORINGENI\u00D8R", TitleLevels.Senior)]
    [InlineData("Sr. Developer", TitleLevels.Senior)]
    public void ShouldReturnExpectedLevel_WhenTitleIsClassified(string title, string? expected) {
        Assert.Equal(expected, TitleLevels.Of(title));
    }
}
