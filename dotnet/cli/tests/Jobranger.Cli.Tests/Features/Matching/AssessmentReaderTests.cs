using System.Text.Json.Nodes;
using Jobranger.Cli.Features.Matching;
using Jobranger.Cli.Tests.Mocks;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;

namespace Jobranger.Cli.Tests.Features.Matching;

public sealed class AssessmentReaderTests {
    private static readonly JsonArray replyYears = LaxGolden.Rows("reply-years.json");

    private static readonly IReadOnlyDictionary<string, Func<string>> brokenReplies = new Dictionary<string, Func<string>> {
        ["{\"extra\": 1}"] = () => Overridden("""{"extra": 1}"""),
        ["{\"label\": \"error\"}"] = () => Overridden("""{"label": "error"}"""),
        ["{\"role_type\": \"sales\"}"] = () => Overridden("""{"role_type": "sales"}"""),
        ["{\"summary\": 5}"] = () => Overridden("""{"summary": 5}"""),
        ["{\"technologies\": [1]}"] = () => Overridden("""{"technologies": [1]}"""),
        ["{\"technologies\": \"Java\"}"] = () => Overridden("""{"technologies": "Java"}"""),
        ["{\"display_title\": 5}"] = () => Overridden("""{"display_title": 5}"""),
        ["{\"is_programming_job\": \"maybe\"}"] = () => Overridden("""{"is_programming_job": "maybe"}"""),
        ["{\"is_programming_job\": 2}"] = () => Overridden("""{"is_programming_job": 2}"""),
        ["{\"checks\": [{\"text\": \"Java\", \"state\": \"met\", \"extra\": 1}]}"] = () => Overridden("""{"checks": [{"text": "Java", "state": "met", "extra": 1}]}"""),
        ["{\"checks\": [{\"text\": \"Java\", \"state\": \"done\"}]}"] = () => Overridden("""{"checks": [{"text": "Java", "state": "done"}]}"""),
        ["{\"match\": {\"status\": \"excellent\"}}"] = () => Overridden("""{"match": {"status": "excellent"}}"""),
        ["{\"match\": {\"required_experience_years\": \"three\"}}"] = () => Overridden("""{"match": {"required_experience_years": "three"}}"""),
        ["{\"match\": {\"extra\": 1}}"] = () => Overridden("""{"match": {"extra": 1}}"""),
        ["misspelled key"] = () => {
            JsonObject payload = MatchingFixtures.Payload();
            payload["summmary"] = payload["summary"]!.DeepClone();
            payload.Remove("summary");
            return payload.ToJsonString();
        },
        ["not json"] = () => "not json",
        ["not an object"] = () => "[]",
        ["lone high surrogate in text"] = () => InSummary("\\ud800"),
        ["lone surrogate in top key"] = () => "{\"\\ud800\":1}",
    };

    public static TheoryData<string> ReplyYearsRows => [
        "2", " 2 ", "0.1e-2", ".5", "1_000", "_1", "1_", "1__0", "inf", "-inf", "nan",
    ];

    public static TheoryData<string> BrokenReplies() => [.. brokenReplies.Keys];

    [Theory]
    [MemberData(nameof(BrokenReplies))]
    public void ShouldRejectReply_WhenFieldBreaksSchema(string name) {
        Assert.Null(MatchingEntry.ParseAssessment(brokenReplies[name]()));
    }

    [Theory]
    [MemberData(nameof(ReplyYearsRows))]
    public void ShouldMatchPython_WhenReplyYearsIsText(string row) {
        JsonNode golden = replyYears.Single(item => item!["text"]!.GetValue<string>() == row)!;
        string id = golden["id"]!.GetValue<string>();
        string? years = golden["years"]?.GetValue<string>();
        JsonObject payload = MatchingFixtures.Payload();
        payload["match"]!["required_experience_years"] = golden["text"]!.GetValue<string>();

        AdAssessment? assessment = MatchingEntry.ParseAssessment(payload.ToJsonString());

        Assert.Equal(
            (id, years is not null, LaxGolden.ReprBits(years)),
            (id, assessment is not null, LaxGolden.Bits(assessment?.Match.RequiredExperienceYears)));
    }

    private static string Overridden(string overrides) =>
        MatchingFixtures.Merge(MatchingFixtures.Payload(), overrides).ToJsonString();

    private static string InSummary(string escape) =>
        MatchingFixtures.Payload().ToJsonString()
            .Replace("\"summary\":\"", "\"summary\":\"" + escape, StringComparison.Ordinal);
}
