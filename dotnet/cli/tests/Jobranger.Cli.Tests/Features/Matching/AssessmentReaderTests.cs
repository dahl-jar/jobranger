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
        ["{\"checks\": [{\"text\": \"Java\"}]}"] = () => Overridden("""{"checks": [{"text": "Java"}]}"""),
        ["{\"match\": {\"status\": \"excellent\"}}"] = () => Overridden("""{"match": {"status": "excellent"}}"""),
        ["{\"match\": {\"evidence\": [1]}}"] = () => Overridden("""{"match": {"evidence": [1]}}"""),
        ["{\"match\": {\"required_experience_years\": \"three\"}}"] = () => Overridden("""{"match": {"required_experience_years": "three"}}"""),
        ["{\"match\": {\"extra\": 1}}"] = () => Overridden("""{"match": {"extra": 1}}"""),
        ["missing field"] = () => {
            JsonObject payload = MatchingFixtures.Payload();
            payload.Remove("summary");
            return payload.ToJsonString();
        },
        ["misspelled key"] = () => {
            JsonObject payload = MatchingFixtures.Payload();
            payload["summmary"] = payload["summary"]!.DeepClone();
            payload.Remove("summary");
            return payload.ToJsonString();
        },
        ["not json"] = () => "not json",
        ["not an object"] = () => "[]",
        ["lone high surrogate in text"] = () => InSummary("\\ud800"),
        ["lone low surrogate in text"] = () => InSummary("\\udc00x"),
        ["lone surrogate in top key"] = () => "{\"\\ud800\":1}",
        ["lone surrogate in match key"] = () => InNestedKey("\"match\":{"),
        ["lone surrogate in checks key"] = () => InNestedKey("\"checks\":[{"),
    };

    public static TheoryData<int> ReplyYearsRows => LaxGolden.Indexes(replyYears);

    public static TheoryData<string> BrokenReplies() => [.. brokenReplies.Keys];

    [Theory]
    [MemberData(nameof(BrokenReplies))]
    public void ShouldRejectReply_WhenFieldBreaksSchema(string name) {
        Assert.Null(MatchingEntry.ParseAssessment(brokenReplies[name]()));
    }

    [Theory]
    [MemberData(nameof(ReplyYearsRows))]
    public void ShouldMatchPython_WhenReplyYearsIsText(int row) {
        JsonNode golden = replyYears[row]!;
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

    private static string InNestedKey(string opening) =>
        MatchingFixtures.Payload().ToJsonString()
            .Replace(opening, opening + """ "\ud800":1,""", StringComparison.Ordinal);
}
