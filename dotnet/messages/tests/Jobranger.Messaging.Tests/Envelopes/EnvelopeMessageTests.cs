using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using Jobranger.Messaging.Envelopes;
using Jobranger.Messaging.Limits;

namespace Jobranger.Messaging.Tests.Envelopes;

public sealed class EnvelopeMessageTests {
    private static readonly string messages = Path.Combine(AppContext.BaseDirectory, "TestData", "Messages");
    private static readonly string goldenFolder = Path.Combine(messages, "fixtures", "envelope");
    private static readonly string invalidFolder = Path.Combine(messages, "fixtures", "envelope-invalid");
    private const string missingPropertyPattern = "*-without-*.json";
    private const long maxSeq = 4294967295;
    private const int dataCiphertextMinChars = 22;
    private const int helloCiphertextMinChars = 4;
    private const int helloCiphertextMaxChars = 5462;
    private const string dataFixture = "data.json";
    private const string helloFixture = "hello.json";

    private static readonly Dictionary<string, int[]> ciphertextBounds = new() {
        [dataFixture] = [dataCiphertextMinChars, MessageLimits.CiphertextB64MaxChars],
        [helloFixture] = [helloCiphertextMinChars, helloCiphertextMaxChars],
    };

    public static TheoryData<string> GoldenFixtures => FileNames(goldenFolder, "*.json");

    public static TheoryData<string> MissingPropertyFixtures => FileNames(invalidFolder, missingPropertyPattern);

    public static TheoryData<string> InvalidFixtures => FileNames(invalidFolder, "*.json");

    [Theory]
    [MemberData(nameof(GoldenFixtures))]
    public void ShouldRoundTripEnvelopeFixture(string fileName) {
        string json = File.ReadAllText(Path.Combine(goldenFolder, fileName));
        Envelope? envelope = JsonSerializer.Deserialize(json, MessagesJsonContext.Default.Envelope);

        string serialized = JsonSerializer.Serialize(envelope!, MessagesJsonContext.Default.Envelope);

        Assert.True(JsonNode.DeepEquals(JsonNode.Parse(json), JsonNode.Parse(serialized)), serialized);
    }

    [Fact]
    public void ShouldCoverEverySchemaProperty() {
        JsonNode schema = JsonNode.Parse(File.ReadAllText(Path.Combine(messages, "envelope.schema.json")))!;
        IEnumerable<string> schemaNames = schema["oneOf"]!.AsArray()
            .Select(reference => reference!["$ref"]!.GetValue<string>().Split('/')[^1])
            .SelectMany(name => schema["$defs"]![name]!["properties"]!.AsObject().Select(property => property.Key))
            .Distinct()
            .Order();

        IEnumerable<string> recordNames = MessagesJsonContext.Default.Envelope.Properties
            .Select(property => property.Name)
            .Order();

        Assert.Equal(schemaNames, recordNames);
    }

    [Theory]
    [MemberData(nameof(MissingPropertyFixtures))]
    public void ShouldRejectEnvelopeWithoutRequiredProperty(string fileName) {
        string json = File.ReadAllText(Path.Combine(invalidFolder, fileName));

        Assert.Throws<JsonException>(() => JsonSerializer.Deserialize(json, MessagesJsonContext.Default.Envelope));
    }

    [Theory]
    [MemberData(nameof(GoldenFixtures))]
    public void ShouldAcceptGoldenEnvelope(string fileName) {
        byte[] json = File.ReadAllBytes(Path.Combine(goldenFolder, fileName));

        bool accepted = EnvelopeRules.TryParse(json, out Envelope? envelope);

        Assert.True(accepted);
        Assert.NotNull(envelope);
        AssertBoundsAccepted(fileName);
    }

    [Theory]
    [MemberData(nameof(InvalidFixtures))]
    public void ShouldRejectInvalidEnvelope(string fileName) {
        byte[] json = File.ReadAllBytes(Path.Combine(invalidFolder, fileName));

        Assert.False(EnvelopeRules.TryParse(json, out _));
    }

    [Fact]
    public void ShouldFindEveryInvalidFixture() {
        Assert.Equal(38, InvalidFixtures.Count);
    }

    private static void AssertBoundsAccepted(string fileName) {
        string text = File.ReadAllText(Path.Combine(goldenFolder, fileName));
        if (fileName == dataFixture) {
            string bounded = text.Replace("\"seq\": 1,", $"\"seq\": {maxSeq},", StringComparison.Ordinal);
            Assert.True(EnvelopeRules.TryParse(Encoding.UTF8.GetBytes(bounded), out _), "seq at max");
        }
        foreach (int length in ciphertextBounds.GetValueOrDefault(fileName) ?? []) {
            JsonNode envelope = JsonNode.Parse(text)!;
            envelope["ciphertext"] = new string('A', length);
            Assert.True(EnvelopeRules.TryParse(Encoding.UTF8.GetBytes(envelope.ToJsonString()), out _), $"ciphertext {length}");
        }
    }

    private static TheoryData<string> FileNames(string folder, string pattern) {
        IEnumerable<string> names = Directory.GetFiles(folder, pattern)
            .Select(Path.GetFileName)
            .OfType<string>()
            .Order();
        return new TheoryData<string>(names);
    }
}
