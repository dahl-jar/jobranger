using Jobranger.Cli.Text;

namespace Jobranger.Cli.Tests.Text;

public sealed class TitleLevelsTests {
    [Theory]
    [InlineData("Experienced trainee", null)]
    [InlineData("Junior Tech Lead", null)]
    [InlineData("Seniority", null)]
    [InlineData("Senior\u00B2", null)]
    [InlineData("senior_dev", null)]
    [InlineData("Srdev", null)]
    [InlineData("Leadership", null)]
    [InlineData("Lead Backend Engineer", TitleLevels.Lead)]
    [InlineData("Teamleder", TitleLevels.Lead)]
    [InlineData("Senior Tech Lead", TitleLevels.Lead)]
    [InlineData("Seniorutvikler", TitleLevels.Senior)]
    [InlineData("SENIORINGENI\u00D8R", TitleLevels.Senior)]
    [InlineData("Sr. Developer", TitleLevels.Senior)]
    [InlineData("erfAren utvikler", TitleLevels.Senior)]
    public void ShouldReturnExpectedLevel_WhenTitleIsClassified(string title, string? expected) {
        Assert.Equal(expected, TitleLevels.Of(title));
    }
}
