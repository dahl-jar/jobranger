using System.Text.Json;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Matching;
using Jobranger.Cli.Features.Profiles;
using Jobranger.Cli.Tests.Mocks;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;
using ProfilesEntry = Jobranger.Cli.Features.Profiles.Profiles;

namespace Jobranger.Cli.Tests.Features.Matching;

public sealed class AdRulesTests {
    private static readonly DateOnly today = new(2026, 10, 9);
    private static readonly AdView ad = MatchingFixtures.Ad;
    private static readonly Match match = MatchingFixtures.StrongMatch;

    private static readonly IReadOnlyDictionary<string, Targets> goldenTargets = new Dictionary<string, Targets> {
        ["narrow"] = MatchingFixtures.AllRoles(),
        ["wide"] = new() { Subfields = ["backend"], Limits = MatchingFixtures.Wide, Places = ["Oslo"], Relocate = false },
    };

    private static readonly Targets hiddenTargets =
        MatchingFixtures.AllRoles() with { Subfields = ["frontend"], Places = ["Bergen"], Relocate = false };

    private static readonly IReadOnlyDictionary<string, (AdView Ad, HiddenKind Kind)> hiddenCases =
        new Dictionary<string, (AdView, HiddenKind)> {
            ["not programming"] = (ad with { IsProgrammingJob = false, RoleType = null }, HiddenKind.Other),
            ["not programming with role"] = (ad with { IsProgrammingJob = false, RoleType = "backend" }, HiddenKind.Other),
            ["role"] = (ad with { RoleType = "backend" }, HiddenKind.Role),
            ["masters"] = (ad with { RequiresMaster = true }, HiddenKind.Masters),
            ["masters before fit"] = (ad with { RequiresMaster = true, Match = null }, HiddenKind.Masters),
            ["place before fit"] = (ad with { Location = "Oslo", Match = null }, HiddenKind.Place),
            ["no match"] = (ad with { Match = null }, HiddenKind.Other),
            ["low code"] = (ad with { Match = match with { IsLowCode = true } }, HiddenKind.Other),
            ["unknown"] = (ad with { Match = match with { Status = "unknown" } }, HiddenKind.Other),
            ["outdated version"] = (ad with { Match = match with { Version = MatchingFixtures.OutdatedVersion } }, HiddenKind.Other),
            ["blocked"] = (ad with { Match = match with { Status = "unsuitable", Blockers = ["SAP required"] } }, HiddenKind.Other),
            ["level"] = (ad with { Label = "lead", Match = match with { RequiredExperienceYears = 8 } }, HiddenKind.Senior),
            ["years"] = (ad with { Match = match with { RequiredExperienceYears = 2.5 } }, HiddenKind.Years),
            ["area before years"] = (ad with { IsProgrammingJob = false, RoleType = null, Match = match with { RequiredExperienceYears = 5 } }, HiddenKind.Other),
        };

    private static readonly Targets placeTargets = MatchingFixtures.AllRoles() with { Places = ["Mo i Rana"], Relocate = false };

    private static readonly IReadOnlyDictionary<string, (AdView Ad, HiddenKind? Kind, Targets Targets)> targetCases =
        new Dictionary<string, (AdView, HiddenKind?, Targets)> {
            ["other city"] = (ad with { Location = "Oslo" }, HiddenKind.Place, placeTargets),
            ["city with suffix"] = (ad with { Location = "Mo i Rana kommune" }, null, placeTargets),
            ["blank location"] = (ad with { Location = "" }, null, placeTargets),
            ["spacing and case"] = (ad with { Location = "MO I  RANA" }, null, placeTargets),
            ["longer city name"] = (ad with { Location = "Mo i Ranaby" }, HiddenKind.Place, placeTargets),
            ["second place"] = (
                ad with { Location = "Mo i Rana" },
                null,
                MatchingFixtures.AllRoles() with { Places = ["Bergen", "Mo i Rana"], Relocate = false }),
            ["relocate on"] = (
                ad with { Location = "Oslo" },
                null,
                MatchingFixtures.AllRoles() with { Places = ["Bergen"], Relocate = true }),
            ["years outside bands"] = (
                ad with { Match = match with { RequiredExperienceYears = 4.0 } },
                HiddenKind.Years,
                MatchingFixtures.AllRoles(new Limits { Years = ["0-1", "1-3", "6+"] })),
            ["masters allowed"] = (
                ad with { RequiresMaster = true },
                null,
                MatchingFixtures.AllRoles(new Limits { HideMasters = false })),
        };

    private static readonly IReadOnlyDictionary<string, (AdView Ad, DisplayFit Fit)> displayCases =
        new Dictionary<string, (AdView, DisplayFit)> {
            ["strong in place"] = (ad, DisplayFit.Strong),
            ["stretch"] = (ad with { Match = match with { Status = "stretch", Gaps = ["Qt"] } }, DisplayFit.Partial),
            ["no match"] = (ad with { Match = null }, DisplayFit.Partial),
            ["outside places"] = (ad with { Location = "Oslo" }, DisplayFit.Partial),
            ["unsuitable"] = (ad with { Match = match with { Status = "unsuitable" } }, DisplayFit.OnRequest),
            ["unknown"] = (ad with { Match = match with { Status = "unknown" } }, DisplayFit.OnRequest),
        };

    public static TheoryData<string> CaseIds() => [.. MatchingCases.All().Keys];

    public static TheoryData<string> HiddenCases() => [.. hiddenCases.Keys, .. targetCases.Keys];

    [Theory]
    [MemberData(nameof(CaseIds))]
    public void ShouldMatchPython_WhenRulesRunOnMatchingCases(string caseId) {
        Profile profile = ProfilesEntry.Load(MatchingFixtures.TestData("profile_user.yaml"));
        AdView caseAd = MatchingCases.Ad(MatchingCases.All()[caseId]);
        Classification result = MatchingEntry.ToClassification(
            MatchingEntry.ParseAssessment(MatchingCases.Replies()[caseId])!,
            caseAd,
            ProfilesEntry.EvidenceIds(profile),
            ProfilesEntry.EducationIds(profile),
            MatchingFixtures.Narrow,
            MatchingFixtures.Version)!;
        AdView classified = caseAd with {
            Label = result.Label,
            Summary = result.Summary,
            RequiresMaster = result.RequiresMaster,
            IsProgrammingJob = result.IsProgrammingJob,
            DisplayTitle = result.DisplayTitle,
            RoleType = result.RoleType,
            Technologies = result.Technologies,
            Requirements = result.Requirements,
            Match = result.Match,
        };
        using JsonDocument golden = JsonDocument.Parse(MatchingFixtures.GoldenText("Rules", "rules.json"));

        string observed = string.Join('|', goldenTargets.Select(pair => Row(classified, pair.Value)));

        string expected = string.Join(
            '|', goldenTargets.Keys.Select(name => GoldenJson.Canonical(golden.RootElement.GetProperty(caseId).GetProperty(name))));
        Assert.Equal(expected, observed);
    }

    [Theory]
    [MemberData(nameof(HiddenCases))]
    public void ShouldGiveHiddenKind_WhenAdFailsRule(string name) {
        (AdView hiddenAd, HiddenKind? kind, Targets targets) = targetCases.TryGetValue(name, out (AdView, HiddenKind?, Targets) found)
            ? found
            : (hiddenCases[name].Ad, hiddenCases[name].Kind, hiddenTargets);

        HiddenKind? hidden = MatchingEntry.HiddenReason(hiddenAd, MatchingFixtures.Version, targets);

        Assert.Equal(kind, hidden);
    }

    [Theory]
    [InlineData("2026-07-10T00:00:00+00:00", true)]
    [InlineData("2026-07-11", false)]
    [InlineData(null, false)]
    [InlineData("Snarest", false)]
    public void ShouldMarkAdStale_WhenPublishedOverNinetyDaysAgo(string? published, bool stale) {
        Assert.Equal(stale, MatchingEntry.IsStale(ad with { Published = published }, today));
    }

    public static TheoryData<string> DisplayCases() => [.. displayCases.Keys];

    [Theory]
    [MemberData(nameof(DisplayCases))]
    public void ShouldGiveDisplayFit_WhenMatchStatusOrPlaceDiffers(string name) {
        (AdView shown, DisplayFit fit) = displayCases[name];

        DisplayFit result = MatchingEntry.DisplayFit(shown, MatchingFixtures.AllRoles() with { Places = ["Bergen"] });

        Assert.Equal(fit, result);
    }

    [Theory]
    [InlineData(MatchingFixtures.Version, true)]
    [InlineData(MatchingFixtures.OutdatedVersion, false)]
    public void ShouldFindCurrentMatch_WhenVersionMatches(string version, bool current) {
        Assert.Equal(current, MatchingEntry.HasCurrentMatch(ad, version));
    }

    private static string Row(AdView classified, Targets targets) {
        HiddenKind? hidden = MatchingEntry.HiddenReason(classified, MatchingFixtures.Version, targets);
        string fit = MatchingEntry.DisplayFit(classified, targets) switch {
            DisplayFit.Strong => "strong",
            DisplayFit.Partial => "partial",
            _ => "on_request",
        };
        return GoldenJson.Row(
            ("display_fit", fit),
            ("hidden", hidden?.ToString().ToLowerInvariant()),
            ("reportable", MatchingEntry.IsReportable(classified, MatchingFixtures.Version, targets)));
    }
}
