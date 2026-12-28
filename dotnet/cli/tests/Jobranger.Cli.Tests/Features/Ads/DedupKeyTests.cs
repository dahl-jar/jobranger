using Jobranger.Cli.Features.Ads;

namespace Jobranger.Cli.Tests.Features.Ads;

public sealed class DedupKeyTests {
    [Theory]
    [InlineData("Org One AS", "Utvikler", "org one:utvikler")]
    [InlineData("Org  One\tASA", " Backend   Utvikler ", "org one:backend utvikler")]
    [InlineData("Org One AS ANS", "Utvikler", "org one:utvikler")]
    [InlineData("AS", "Utvikler", ":utvikler")]
    [InlineData("AS Org One", "Utvikler", "as org one:utvikler")]
    [InlineData("ÆRLIG AS", "Søk", "ærlig:søk")]
    public void ShouldBuildPythonKey_WhenCompanyAndTitleAreGiven(string company, string title, string expected) {
        Assert.Equal(expected, DedupKey.For(company, title));
    }
}
