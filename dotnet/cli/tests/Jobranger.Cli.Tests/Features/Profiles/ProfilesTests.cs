using System.Text.Json.Nodes;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Matching;
using Jobranger.Cli.Features.Profiles;
using Jobranger.Cli.Tests.Mocks;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;
using ProfilesEntry = Jobranger.Cli.Features.Profiles.Profiles;

namespace Jobranger.Cli.Tests.Features.Profiles;

public sealed class ProfilesTests : IDisposable {
    private const string contextPath = "/config/context.yaml";
    private const string profileName = "profile.yaml";
    private const string idSuffix = ".id";
    private const string crashOutcome = "rejected";
    private const string jsonNull = "null";

    private static readonly JsonArray profileForms = LaxGolden.Rows("profile.json");
    private static readonly Dictionary<string, ConfigProblem> pythonProblems = new(StringComparer.Ordinal) {
        ["string_type"] = ConfigProblem.NotText,
        ["float_type"] = ConfigProblem.NotNumber,
        ["float_parsing"] = ConfigProblem.NotNumber,
        ["bool_type"] = ConfigProblem.NotBoolean,
        ["bool_parsing"] = ConfigProblem.NotBoolean,
        ["greater_than_equal"] = ConfigProblem.BelowZero,
        ["missing"] = ConfigProblem.Required,
        ["extra_forbidden"] = ConfigProblem.UnknownKey,
        ["tuple_type"] = ConfigProblem.NotList,
        ["model_type"] = ConfigProblem.NotSection,
        ["string_too_long"] = ConfigProblem.TooLong,
    };

    private readonly TempDir temp = new();

    public static TheoryData<string> ProfileFormRows => [
        "document 'summary: s\\n'", "document ''", "document 'summary: s\\nsummary: t\\nprofessional_years: 1\\n'",
        "document 'summary: s\\nprofessional_years: 1\\nextra: 1\\n'",
        "document 'summary: s\\nprofessional_years: 1\\nlanguages: abc\\n'",
        "document \"summary: s\\nprofessional_years: 1\\nlanguages: [a, ~, '']\\n\"",
        "document 'summary: s\\nprofessional_years: 1\\nprojects: {}\\n'",
        "document 'summary: s\\nprofessional_years: 1\\nprojects:\\n  -\\n'",
        "document 'summary: s\\nprofessional_years: 1\\nprojects:\\n  - id: abc\\n    name: n\\n'", "summary '1'",
        "summary '1.5'", "summary 'true'", "summary 'null'", "summary '2024-01-01'", "summary \"'1'\"",
        "summary 'yes'", "summary '!!str 5'", "summary 'a\\u2028b'", "summary '\"a\\u2028b\"'", "summary 'a\\x85b'",
        "summary '|\\n  a\\u2028b'", "summary 'a\\x07b'", "summary 'a\\tb'", "summary \"'a\\tb'\"",
        "professional_years '1_000'", "professional_years '0x10'", "professional_years '0b11'",
        "professional_years '0o17'", "professional_years '1.5e3'", "professional_years \"'1.5'\"",
        "professional_years 'true'", "professional_years '-1'", "professional_years '.nan'",
        "professional_years 'null'", "professional_years 'abc'", "has_master 'true'", "has_master '1'",
        "has_master '2'", "has_master 'yes'", "has_master 'no'", "has_master 'abc'", "has_master 'null'",
        "evidence.id 'abc'", "evidence.id 'a'", "evidence.start '2024-01'", "evidence.start 'null'",
        "evidence.start 'abc'", "evidence.start '1'",
    ];

    public void Dispose() => temp.Dispose();

    [Fact]
    public void ShouldEqualGolden_WhenProfileHasDatesAndAccents() {
        Profile profile = ProfilesEntry.Load(MatchingFixtures.TestData("profile_dated.yaml"));

        string text = ProfilesEntry.Text(profile);

        Assert.Equal(MatchingFixtures.GoldenText("Profiles", "profile-dated.txt"), text);
    }

    [Fact]
    public void ShouldKeepStrongFit_WhenEvidenceIsAboutMe() {
        Assert.Equal(
            ("strong", "strong"),
            (MatchStatus("about_me"), MatchStatus("doc_cv_notes_md")));
    }

    [Theory]
    [MemberData(nameof(ProfileFormRows))]
    public void ShouldMatchPython_WhenProfileFieldUsesYamlForm(string row) {
        JsonNode golden = profileForms.Single(item => item!["id"]!.GetValue<string>() == row)!;
        string id = golden["id"]!.GetValue<string>();
        string field = golden["field"]!.GetValue<string>();
        JsonObject expect = golden["expect"]!.AsObject();
        string path = Write(golden["yaml"]!.GetValue<string>());

        string outcome = Outcome(path, field, expect.ContainsKey("crash"));

        Assert.Equal((id, Expected(id, field, expect)), (id, outcome));
    }

    private static string? MatchStatus(string evidenceId) {
        Profile profile = ProfilesEntry.Load(MatchingFixtures.TestData("profile_user.yaml"));
        UserContext context = ProfilesEntry.WithDoc(
            ProfilesEntry.WithAbout(new UserContext(), ContextFixtures.About),
            ContextFixtures.Doc.Name,
            ContextFixtures.Doc.Text,
            ContextFixtures.Today);
        JsonObject payload = MatchingFixtures.Payload();
        payload["match"]!["evidence"] = new JsonArray(evidenceId);
        Classification? result = MatchingEntry.ToClassification(
            MatchingEntry.ParseAssessment(payload.ToJsonString())!,
            MatchingFixtures.Ad,
            ProfilesEntry.CandidateEvidence(profile, context, contextPath),
            ProfilesEntry.EducationIds(profile),
            MatchingFixtures.Narrow,
            MatchingFixtures.Version);
        return result?.Match?.Status;
    }

    private static string Expected(string id, string field, JsonObject expect) {
        if (expect.ContainsKey("crash")) {
            return crashOutcome;
        }
        if (expect["errors"] is JsonArray errors) {
            return Errors(errors.Select(item => PythonError(
                id, item!["loc"]!.GetValue<string>(), item["type"]!.GetValue<string>())));
        }
        JsonNode? value = expect["value"];
        return field switch {
            "document" => string.Empty,
            "professional_years" => LaxGolden.ReprBits(value!.GetValue<string>()).ToString()!,
            _ => value?.ToJsonString() ?? jsonNull,
        };
    }

    private static (string Location, ConfigProblem Problem) PythonError(string id, string location, string type) {
        ConfigProblem problem = type switch {
            "string_pattern_mismatch" when location.EndsWith(idSuffix, StringComparison.Ordinal) =>
                ConfigProblem.NotEvidenceId,
            "string_pattern_mismatch" => ConfigProblem.NotMonth,
            _ when pythonProblems.TryGetValue(type, out ConfigProblem mapped) => mapped,
            _ => throw new InvalidOperationException(id + ": no C# problem for Python error type " + type),
        };
        return (location.Length == 0 ? profileName : location, problem);
    }

    private static string Outcome(string path, string field, bool rejectedOnly) {
        Profile profile;
        try {
            profile = ProfilesEntry.Load(path);
        } catch (ConfigInvalidException error) {
            return rejectedOnly ? crashOutcome : Errors(error.Errors.Select(item => (item.Location, item.Problem)));
        }
        Evidence? evidence = profile.Projects.Count > 0 ? profile.Projects[0] : null;
        return field switch {
            "document" => string.Empty,
            "professional_years" => LaxGolden.Bits(profile.ProfessionalYears).ToString()!,
            "summary" => Json(profile.Summary),
            "has_master" => JsonValue.Create(profile.HasMaster).ToJsonString(),
            "languages" => Texts(profile.Languages),
            "stack" => Texts(profile.Stack),
            "evidence.id" => Json(evidence?.Id),
            "evidence.name" => Json(evidence?.Name),
            "evidence.facts" => Json(evidence?.Facts),
            "evidence.start" => Json(evidence?.Start),
            "evidence.end" => Json(evidence?.End),
            _ => throw new InvalidOperationException("no profile field " + field),
        };
    }

    private static string Json(string? text) => JsonValue.Create(text)?.ToJsonString() ?? jsonNull;

    private static string Texts(IReadOnlyList<string> items) =>
        new JsonArray([.. items.Select(item => (JsonNode?)JsonValue.Create(item))]).ToJsonString();

    private static string Errors(IEnumerable<(string Location, ConfigProblem Problem)> errors) =>
        string.Join("; ", errors.Select(error => error.Location + " " + error.Problem).Order(StringComparer.Ordinal));

    private string Write(string text) {
        string path = temp.File("profile.yaml");
        File.WriteAllText(path, text);
        return path;
    }
}
