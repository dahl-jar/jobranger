using System.Text;
using System.Text.Json.Nodes;
using System.Text.Json.Serialization.Metadata;
using Jobranger.Messaging.Payloads;

namespace Jobranger.Messaging.Tests.Payloads;

public sealed class PayloadCodecTests {
    private const int goldenCount = 55;
    private const int invalidCount = 160;
    private const byte quote = (byte)'"';
    private const byte backslash = (byte)'\\';

    public static TheoryData<string> GoldenFixtures => PayloadFixtures.GoldenNames;

    public static TheoryData<string> InvalidFixtures => PayloadFixtures.InvalidNames;

    private static ReadOnlySpan<byte> JsonWhiteSpace => " \n\r\t"u8;

    [Theory]
    [MemberData(nameof(GoldenFixtures))]
    public void ShouldWriteFixtureBytes_WhenFixtureIsGolden(string fileName) {
        byte[] golden = PayloadFixtures.Golden(fileName);
        IPayload decoded = PayloadCodec.DecodePayload(golden);

        byte[] encoded = PayloadCodec.Encode(decoded);

        Assert.Equal(Encoding.UTF8.GetString(Minified(golden)), Encoding.UTF8.GetString(encoded));
    }

    [Theory]
    [MemberData(nameof(InvalidFixtures))]
    public void ShouldRejectPayload_WhenFixtureIsInvalid(string fileName) {
        byte[] invalid = PayloadFixtures.Invalid(fileName);

        Assert.Throws<ContractException>(() => PayloadCodec.DecodePayload(invalid));
    }

    [Fact]
    public void ShouldFindEveryPayloadFixture_WhenFixturesAreLinked() {
        Assert.Equal((goldenCount, invalidCount), (GoldenFixtures.Count, InvalidFixtures.Count));
    }

    [Fact]
    public void ShouldCoverEverySchemaProperty_WhenPayloadRecordsAreChecked() {
        JsonObject schema = PayloadFixtures.Schema;
        JsonObject definitions = schema["$defs"]!.AsObject();
        List<string> mismatches = [];

        foreach (JsonNode? reference in schema["oneOf"]!.AsArray()) {
            JsonObject definition = Resolve(reference!.AsObject(), definitions);
            string tag = definition["properties"]!["type"]!["const"]!.GetValue<string>();
            if (PayloadTypes.ByTag.TryGetValue(tag, out JsonTypeInfo? info)) {
                Compare(definition, info, tag, definitions, mismatches);
            } else {
                mismatches.Add(tag);
            }
        }

        Assert.Empty(mismatches);
    }

    private static byte[] Minified(byte[] json) {
        List<byte> compact = new(json.Length);
        bool inString = false;
        bool escaped = false;
        foreach (byte current in json) {
            if (inString) {
                compact.Add(current);
                if (escaped) {
                    escaped = false;
                } else if (current == backslash) {
                    escaped = true;
                } else if (current == quote) {
                    inString = false;
                }
            } else if (!JsonWhiteSpace.Contains(current)) {
                compact.Add(current);
                inString = current == quote;
            }
        }
        return [.. compact];
    }

    private static void Compare(JsonObject definition, JsonTypeInfo info, string where, JsonObject definitions, List<string> mismatches) {
        JsonObject properties = definition["properties"]!.AsObject();
        Dictionary<string, JsonPropertyInfo> record = info.Properties.ToDictionary(property => property.Name, StringComparer.Ordinal);
        mismatches.AddRange(properties.Select(property => property.Key).Except(record.Keys).Select(name => $"{where}.{name} has no record property"));
        mismatches.AddRange(record.Keys.Except(properties.Select(property => property.Key)).Select(name => $"{where}.{name} is not in the schema"));
        foreach ((string name, JsonNode? node) in properties) {
            JsonObject? child = ObjectDefinition(node!.AsObject(), definitions);
            if (child is null || !record.TryGetValue(name, out JsonPropertyInfo? property)) {
                continue;
            }
            JsonTypeInfo childInfo = ElementInfo(property.PropertyType);
            if (childInfo.Kind == JsonTypeInfoKind.Object) {
                Compare(child, childInfo, $"{where}.{name}", definitions, mismatches);
            } else {
                mismatches.Add($"{where}.{name} is not an object record");
            }
        }
    }

    private static JsonTypeInfo ElementInfo(Type type) {
        JsonTypeInfo info = MessagesJsonContext.Default.GetTypeInfo(Nullable.GetUnderlyingType(type) ?? type)!;
        return info.Kind == JsonTypeInfoKind.Enumerable ? MessagesJsonContext.Default.GetTypeInfo(info.ElementType!)! : info;
    }

    private static JsonObject? ObjectDefinition(JsonObject node, JsonObject definitions) {
        JsonObject resolved = Resolve(node, definitions);
        if (resolved.ContainsKey("properties")) {
            return resolved;
        }
        if (resolved["items"] is JsonObject items) {
            return ObjectDefinition(items, definitions);
        }
        return resolved["anyOf"]?.AsArray()
            .Select(branch => ObjectDefinition(branch!.AsObject(), definitions))
            .FirstOrDefault(branch => branch is not null);
    }

    private static JsonObject Resolve(JsonObject node, JsonObject definitions) =>
        node["$ref"] is JsonValue reference
            ? Resolve(definitions[reference.GetValue<string>().Split('/')[^1]]!.AsObject(), definitions)
            : node;
}
