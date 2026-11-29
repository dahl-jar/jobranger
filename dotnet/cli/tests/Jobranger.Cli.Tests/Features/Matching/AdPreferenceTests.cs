using Jobranger.Cli.Features.Matching;
using Jobranger.Cli.Tests.Mocks;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;

namespace Jobranger.Cli.Tests.Features.Matching;

public sealed class AdPreferenceTests {
    private const string applyUrl = "https://jobs.example.test/apply";
    private const string expired = "expired";

    private static readonly AdView ad = MatchingFixtures.Ad;
    private static readonly Match match = MatchingFixtures.StrongMatch;
    private static readonly Match stale = match with { Version = MatchingFixtures.OutdatedVersion };

    private static readonly IReadOnlyDictionary<string, Match> blockedMatches = new Dictionary<string, Match> {
        ["unsuitable"] = match with { Status = "unsuitable" },
        ["blockers"] = match with { Status = "stretch", Blockers = ["SAP required"] },
        ["low code"] = match with { IsLowCode = true },
    };

    [Fact]
    public void ShouldMergeGroupFields_WhenMembersDiffer() {
        AdView classified = ad with {
            Id = "nav:1",
            Source = "nav",
            Description = "Short.",
            Summary = "Backend work.",
            DisplayTitle = "Backend Developer",
            RoleType = "backend",
            Technologies = ["Java"],
            Requirements = ["Bachelor"],
            RequiresMaster = true,
            Deadline = "2026-11-02",
            Published = "2026-10-02",
            Label = "junior",
        };
        AdView direct = ad with {
            Id = "ashby:org:1",
            Source = "ashby:org",
            Description = "A much longer description of the same role.",
            DisplayTitle = null,
            Match = stale,
            Technologies = ["Java", "Kotlin", "Go"],
            Deadline = "2026-11-01",
            Published = "2026-10-03",
            ApplyUrl = applyUrl,
            ApplyStatus = expired,
            Republished = true,
            Label = "junior",
        };

        AdView merged = MatchingEntry.PreferredAd([classified, direct], MatchingFixtures.Version);

        Assert.Equal(
            ("ashby:org:1", "A much longer description of the same role.", "Backend work.", "Backend Developer", "backend",
                "Java", "Bachelor", true, true, match, "junior", "2026-11-01", "2026-10-02", true, expired, applyUrl),
            (merged.Id, merged.Description, merged.Summary, merged.DisplayTitle, merged.RoleType,
                merged.Technologies.Single(), merged.Requirements.Single(), merged.RequiresMaster, merged.IsProgrammingJob,
                merged.Match, merged.Label, merged.Deadline, merged.Published, merged.Republished, merged.ApplyStatus,
                merged.ApplyUrl));
        AssertFirstApplyUrl();
        AssertLabel("lead", ["junior", "senior", "lead"]);
        AssertLabel("senior", ["junior", "senior"]);
        AssertBlockedMatchWins();
    }

    private static void AssertFirstApplyUrl() {
        AdView selected = ad with { Id = "ashby:org:1", Source = "ashby:org" };
        AdView other = ad with { Id = "finn:1", ApplyUrl = applyUrl };

        Assert.Equal(applyUrl, MatchingEntry.PreferredAd([selected, other], MatchingFixtures.Version).ApplyUrl);
    }

    private static void AssertLabel(string expected, string[] labels) {
        AdView[] members = [.. labels.Select((label, index) => ad with {
            Id = $"finn:{index + 1}",
            Label = label,
            Match = index == 0 ? match : stale,
        })];

        Assert.Equal(expected, MatchingEntry.PreferredAd(members, MatchingFixtures.Version).Label);
    }

    private static void AssertBlockedMatchWins() {
        foreach (Match blocked in blockedMatches.Values) {
            AdView safe = ad with { Id = "finn:1", Technologies = ["Java", "Kotlin"] };
            AdView other = ad with { Id = "nav:1", Source = "nav", Match = blocked };

            Assert.Equal(blocked, MatchingEntry.PreferredAd([safe, other], MatchingFixtures.Version).Match);
        }
    }
}
