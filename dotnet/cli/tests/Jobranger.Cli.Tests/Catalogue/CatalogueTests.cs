using Jobranger.Cli.Catalogue;
using Jobranger.Cli.Config;
using CatalogueEntry = Jobranger.Cli.Catalogue.Catalogue;

namespace Jobranger.Cli.Tests.Catalogue;

public sealed class CatalogueTests {
    public static TheoryData<string> DeveloperTitles => Titles(
        "developer_titles.txt", "Utviklerkonsulent", "Mobilutviklere", "IT-konsulent", "Systemkonsulent Java");

    public static TheoryData<string> OtherTitles => Titles(
        "other_titles.txt", "Prosessingeniører", "Systemkonsulent", "Senior Cloud Architect",
        "Lag it bra", "B2B-selger av treningsprogrammer");

    [Theory]
    [MemberData(nameof(DeveloperTitles))]
    public void ShouldMatchTitle_WhenTitleIsDeveloperWork(string title) {
        SourcePlan plan = CatalogueEntry.Load().PlanFor(new Targets());

        Assert.True(plan.TitleMatches(title));
    }

    [Theory]
    [MemberData(nameof(OtherTitles))]
    public void ShouldNotMatchTitle_WhenTitleIsOtherWork(string title) {
        SourcePlan plan = CatalogueEntry.Load().PlanFor(new Targets());

        Assert.False(plan.TitleMatches(title));
    }

    [Fact]
    public void ShouldNotMatchTitle_WhenTitleIsOverLimit() {
        SourcePlan plan = CatalogueEntry.Load().PlanFor(new Targets());

        Assert.False(plan.TitleMatches("Systemutvikler " + new string('x', 1000)));
    }

    [Theory]
    [InlineData("game", "Unity Gameplay")]
    [InlineData("backend", "ASP.NET")]
    public void ShouldMatchRoleWord_WhenRoleIsSelected(string role, string title) {
        SourcePlan plan = CatalogueEntry.Load().PlanFor(new Targets { Subfields = [role] });

        Assert.True(plan.TitleMatches(title));
    }

    [Fact]
    public void ShouldSkipOnlyLeadTitles_WhenSeniorLevelIsOn() {
        Targets targets = new() { Limits = new Limits { Levels = ["junior", "senior"] } };

        SourcePlan plan = CatalogueEntry.Load().PlanFor(targets);

        Assert.Equal(["lead", "senior"], CatalogueEntry.Load().PlanFor(new Targets()).SkipTitleLevels.Order());
        Assert.Equal(["lead"], plan.SkipTitleLevels);
    }

    private static TheoryData<string> Titles(string name, params string[] selected) =>
        [.. File.ReadAllLines(Path.Combine(AppContext.BaseDirectory, "TestData", "Catalogue", name))
            .Where(selected.Contains)];
}
