using System.Text.Json;
using System.Text.Json.Nodes;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Matching;
using Jobranger.Cli.Features.Profiles;
using Jobranger.Cli.Tests.Mocks;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;
using ProfilesEntry = Jobranger.Cli.Features.Profiles.Profiles;

namespace Jobranger.Cli.Tests.Features.Matching;

public sealed class ClassifierTests {
    private static readonly IReadOnlyDictionary<string, (Action<JsonObject> Match, Action<JsonObject>? Payload)> unusableFields =
        new Dictionary<string, (Action<JsonObject>, Action<JsonObject>?)> {
            ["empty evidence"] = (match => MatchingFixtures.Merge(match, """{"evidence": []}"""), null),
            ["education only"] = (match => MatchingFixtures.Merge(match, """{"evidence": ["education"]}"""), null),
            ["blank reason"] = (match => MatchingFixtures.Merge(match, """{"reason": " "}"""), null),
            ["negative years"] = (match => MatchingFixtures.Merge(match, """{"required_experience_years": -1}"""), null),
            ["infinite years"] = (match => MatchingFixtures.Merge(match, """{"required_experience_years": "inf"}"""), null),
            ["nan years"] = (match => MatchingFixtures.Merge(match, """{"required_experience_years": "nan"}"""), null),
            ["unknown evidence id"] = (match => match["evidence"] = new JsonArray("sap_certification"), null),
            ["blank display title"] = (_ => { }, payload => payload["display_title"] = " "),
            ["no display title"] = (_ => { }, payload => payload["display_title"] = null),
            ["no role type"] = (_ => { }, payload => payload["role_type"] = null),
        };

    public static TheoryData<string> UnusableFields() => [.. unusableFields.Keys];

    public static TheoryData<string> CaseIds() => [.. MatchingCases.All().Keys];

    [Theory]
    [MemberData(nameof(CaseIds))]
    public void ShouldEqualGolden_WhenClassifyingMatchingCase(string caseId) {
        Profile profile = ProfilesEntry.Load(MatchingFixtures.TestData("profile_user.yaml"));
        AdAssessment assessment = MatchingEntry.ParseAssessment(MatchingCases.Replies()[caseId])!;
        using JsonDocument golden = JsonDocument.Parse(MatchingFixtures.GoldenText("Classify", "classifications.json"));
        JsonElement expected = golden.RootElement.GetProperty(caseId);

        Classification? result = MatchingEntry.ToClassification(
            assessment,
            MatchingCases.Ad(MatchingCases.All()[caseId]),
            ProfilesEntry.EvidenceIds(profile),
            ProfilesEntry.EducationIds(profile),
            MatchingFixtures.Narrow,
            MatchingFixtures.Version);

        Assert.Equal(GoldenJson.Canonical(expected), result is null ? "null" : Canonical(result));
    }

    [Theory]
    [MemberData(nameof(UnusableFields))]
    public void ShouldDropMatch_WhenFieldIsUnusable(string name) {
        (Action<JsonObject> editMatch, Action<JsonObject>? editPayload) = unusableFields[name];

        Classification? result = Classify(editMatch, editPayload);

        Assert.Null(result);
    }

    [Theory]
    [InlineData("Build services. Requires a master’s degree in computer science.", true)]
    [InlineData("Build services with a relevant master's degree.", true)]
    [InlineData("Build services. Requires a master's degree or a bachelor's degree.", false)]
    [InlineData("Build services. A master's degree is preferred.", false)]
    public void ShouldReadMasterFlag_WhenSummaryNamesDegree(string summary, bool required) {
        Classification? result = Classify(_ => { }, payload => payload["summary"] = summary);

        Assert.Equal(required, result?.RequiresMaster);
    }

    private static Classification? Classify(
        Action<JsonObject> editMatch, Action<JsonObject>? editPayload = null, AdView? ad = null) {
        JsonObject payload = MatchingFixtures.Payload();
        editMatch(payload["match"]!.AsObject());
        editPayload?.Invoke(payload);
        AdAssessment assessment = MatchingEntry.ParseAssessment(payload.ToJsonString())!;
        return MatchingEntry.ToClassification(
            assessment,
            ad ?? MatchingFixtures.Ad,
            MatchingFixtures.EvidenceIds,
            MatchingFixtures.EducationIds,
            MatchingFixtures.Narrow,
            MatchingFixtures.Version);
    }

    private static string Canonical(Classification result) => GoldenJson.Row(
        ("label", result.Label),
        ("summary", result.Summary),
        ("requires_master", result.RequiresMaster),
        ("is_programming_job", result.IsProgrammingJob),
        ("display_title", result.DisplayTitle),
        ("role_type", result.RoleType),
        ("technologies", result.Technologies),
        ("requirements", result.Requirements),
        ("assessment", MatchingEntry.EncodeMatch(result.Match, result.Checks)));
}
