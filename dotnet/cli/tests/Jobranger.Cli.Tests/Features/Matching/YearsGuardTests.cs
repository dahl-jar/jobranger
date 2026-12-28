using System.Text.Json;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Matching;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Features.Matching;

public sealed class YearsGuardTests {
    private static readonly string tablePath =
        Path.Combine(AppContext.BaseDirectory, "TestData", "Messages", "matching", "years_cases.json");
    private static readonly Dictionary<string, JsonElement> cases = Load();

    public static TheoryData<string> CaseIds() => [
        "forte_soft_heading", "forte_range", "eldurai_plus", "bare_range", "minst_written",
        "apostrophe_curly_years", "title_phrase", "no_description", "lowest_mandatory", "preferred_item_skipped",
        "preference_fordel", "preference_plus", "adverb_before", "adverb_after", "equivalent_route",
        "graduate_route", "education_duration", "duration_then_experience", "bare_number",
        "flat_list_preference_elsewhere", "flat_list_preference_before_noun", "clause_after_comma", "equal_cap",
        "model_lower", "model_higher", "no_cap",
    ];

    [Theory]
    [MemberData(nameof(CaseIds))]
    public void ShouldApplyGuard_ForCase(string id) {
        JsonElement row = cases[id];
        Match match = MatchingFixtures.StrongMatch with { RequiredExperienceYears = Number(row, "model_years") };
        Limits limits = new() { Years = [.. row.GetProperty("bands").EnumerateArray().Select(band => band.GetString()!)] };

        Match result = YearsGuard.Apply(match, Title(row), Description(row), limits);

        Assert.Equal(
            (row.GetProperty("status").GetString(), Number(row, "years")),
            (result.Status, result.RequiredExperienceYears));
    }

    private static string Title(JsonElement row) => row.GetProperty("title").GetString()!;

    private static string? Description(JsonElement row) => row.GetProperty("description").GetString();

    private static double? Number(JsonElement row, string field) =>
        row.GetProperty(field).ValueKind == JsonValueKind.Null ? null : row.GetProperty(field).GetDouble();

    private static Dictionary<string, JsonElement> Load() {
        using JsonDocument document = JsonDocument.Parse(File.ReadAllBytes(tablePath));
        return document.RootElement.EnumerateArray()
            .ToDictionary(row => row.GetProperty("id").GetString()!, row => row.Clone(), StringComparer.Ordinal);
    }
}
